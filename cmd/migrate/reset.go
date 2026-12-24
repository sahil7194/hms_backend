package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"hms_backend/internal/config"
	"hms_backend/internal/database"
)

const productionPhrase = "DELETE ALL PRODUCTION DATA"

var errCancelled = errors.New("reset cancelled: nothing was changed")

// target is the database about to be erased, as shown to the person confirming.
type target struct {
	name, host string
	// production is the reason two confirmations are needed; empty = one is enough.
	production string
}

// resetTarget treats everything as production unless APP_ENV names a non-production environment
// AND the database is on this machine. A forgotten APP_ENV, or a local .env pointing at a remote
// server, therefore gets the strict treatment.
func resetTarget(appEnv string, c config.DB) (target, error) {
	t := target{host: "local file"}
	local := true
	if c.Driver == config.DriverSQLite {
		path, _, _ := strings.Cut(strings.TrimPrefix(c.URL, "file:"), "?")
		t.name = filepath.Base(path)
	} else {
		pc, err := pgx.ParseConfig(c.URL)
		if err != nil {
			return t, errors.New("DB_URL could not be parsed") // the pgx error may repeat the URL
		}
		t.name, t.host = pc.Database, pc.Host
		hosts := []string{pc.Host}
		for _, f := range pc.Fallbacks {
			hosts = append(hosts, f.Host)
		}
		local = !slices.ContainsFunc(hosts, func(h string) bool { return !isLocalHost(h) })
	}
	if t.name == "" {
		return t, errors.New("DB_URL does not name a database")
	}
	switch env := strings.ToLower(strings.TrimSpace(appEnv)); {
	case env == "":
		t.production = "APP_ENV is not set"
	case !slices.Contains([]string{"local", "test", "staging"}, env):
		t.production = "APP_ENV=" + env
	case !local:
		t.production = "the database is on another server"
	}
	return t, nil
}

func isLocalHost(h string) bool {
	ip := net.ParseIP(h)
	return h == "localhost" || strings.HasPrefix(h, "/") || (ip != nil && ip.IsLoopback())
}

// runReset erases the database and creates the empty tables again.
func runReset(ctx context.Context, appEnv string, c config.DB, db *database.DB, in io.Reader, out io.Writer) error {
	t, err := resetTarget(appEnv, c)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "This ERASES database %q (%s): every clinic, user, patient and invoice. It cannot be undone.\n", t.name, t.host)
	for _, table := range []string{"clinics", "users"} {
		var n int64
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&n); err == nil { // not migrated: nothing to show
			fmt.Fprintf(out, "  %-8s %d\n", table, n)
		}
	}
	if err := confirm(t, in, out); err != nil {
		return err
	}

	if err := database.Wipe(ctx, db); err != nil {
		return fmt.Errorf("reset failed, nothing was changed: %w", err)
	}
	sets := []database.Set{database.Public}
	if db.IsSQLite() {
		sets = append(sets, database.Tenant) // shared database: no onboarding step creates these
	}
	if err := database.MigrateUp(db, sets...); err != nil {
		return fmt.Errorf("data erased, but creating the tables failed (fix it, then run: make migrate-up): %w", err)
	}
	fmt.Fprintln(out, "database reset: all tables are empty.")
	fmt.Fprintln(out, "next: make seed (permissions, roles, plans) or make seed-demo (demo logins too)")
	return nil
}

func confirm(t target, in io.Reader, out io.Writer) error {
	r := bufio.NewReader(in)
	ask := func(prompt, want string) error {
		fmt.Fprintf(out, "%s\n> ", prompt)
		line, _ := r.ReadString('\n') // EOF leaves line empty, which never matches
		if strings.TrimSpace(line) != want {
			return errCancelled
		}
		return nil
	}
	if t.production == "" {
		return ask("Type yes to continue.", "yes")
	}
	fmt.Fprintf(out, "\nPRODUCTION (%s): two confirmations needed. Make sure you have a backup.\n", t.production)
	if err := ask(fmt.Sprintf("1/2  Type the database name (%s).", t.name), t.name); err != nil {
		return err
	}
	return ask(fmt.Sprintf("2/2  Last step. Type %s", productionPhrase), productionPhrase)
}

// isTerminal: a person must answer, so piped or scripted input is refused.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
