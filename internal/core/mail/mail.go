// Package mail sends transactional email. Only a log sender exists for now:
// plug in SMTP / a provider by implementing Sender.
package mail

import (
	"context"
	"log/slog"
)

type Message struct {
	To      string
	Subject string
	Body    string
}

type Sender interface {
	Send(ctx context.Context, m Message) error
}

// LogSender writes the message to the log instead of sending it (local / test).
type LogSender struct{}

func (LogSender) Send(ctx context.Context, m Message) error {
	slog.InfoContext(ctx, "mail (not sent: log sender)", "to", m.To, "subject", m.Subject, "body", m.Body)
	return nil
}
