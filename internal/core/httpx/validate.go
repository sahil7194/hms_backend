package httpx

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	e164Pattern  = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
)

// Required checks a *string is present and not blank.
func (e Errors) Required(field string, v *string) bool {
	if v == nil || strings.TrimSpace(*v) == "" {
		e.Add(field, field+" is required")
		return false
	}
	return true
}

// MaxLen checks length in characters when v is set.
func (e Errors) MaxLen(field string, v *string, max int) {
	if v != nil && utf8.RuneCountInString(*v) > max {
		e.Add(field, field+" may not be longer than "+itoa(max)+" characters")
	}
}

// Email checks format when v is set and not blank.
func (e Errors) Email(field string, v *string) {
	if v != nil && *v != "" && (!emailPattern.MatchString(*v) || len(*v) > 255) {
		e.Add(field, field+" must be a valid email address")
	}
}

// Phone checks E.164 when v is set and not blank.
func (e Errors) Phone(field string, v *string) {
	if v != nil && *v != "" && !e164Pattern.MatchString(*v) {
		e.Add(field, field+" must be in E.164 format, e.g. +919812345678")
	}
}

// OneOf checks membership when v is set.
func (e Errors) OneOf(field string, v *string, allowed ...string) {
	if v == nil {
		return
	}
	for _, a := range allowed {
		if *v == a {
			return
		}
	}
	e.Add(field, field+" must be one of: "+strings.Join(allowed, ", "))
}

// Password checks the password rules and that confirm matches.
func (e Errors) Password(field string, v *string, confirmField string, confirm *string) {
	if !e.Required(field, v) {
		return
	}
	n := utf8.RuneCountInString(*v)
	if n < 8 {
		e.Add(field, field+" must be at least 8 characters")
	} else if len(*v) > 72 {
		e.Add(field, field+" may not be longer than 72 bytes")
	}
	if confirmField != "" && (confirm == nil || *confirm != *v) {
		e.Add(confirmField, confirmField+" does not match "+field)
	}
}

func IsEmail(s string) bool { return emailPattern.MatchString(s) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
