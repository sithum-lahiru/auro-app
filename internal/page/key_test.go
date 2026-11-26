package page_test

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/page"
)

func TestAKeyCursorRoundTrips(t *testing.T) {
	for _, key := range []string{
		"", // registry keys may be empty, and a page may end on one
		"privacy-act-starter",
		"northwind_access:v2",
		strings.Repeat("a", 300), // registry keys have no length limit
	} {
		s := page.KeyCursor{Key: key}.String()
		if !base64URL.MatchString(s) {
			t.Errorf("%q isn't base64url without padding", s)
		}
		got, err := page.ParseKey(s)
		if err != nil {
			t.Fatalf("ParseKey(%q): %v", s, err)
		}
		if got.Key != key {
			t.Errorf("got %q, want %q", got.Key, key)
		}
	}
}

func TestParseKeyRefusesWhatItDidntMake(t *testing.T) {
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

	// The control: this one is what String writes, so each case below is refused
	// for the one thing it changes.
	if _, err := page.ParseKey(enc("key:approved-models")); err != nil {
		t.Fatalf("the control cursor was refused: %v", err)
	}
	timeCursor := page.Cursor{At: time.Date(2026, 1, 12, 9, 30, 0, 0, time.UTC), ID: uuid.Must(uuid.NewV7())}.String()
	for _, c := range []struct{ name, cursor string }{
		{"empty", ""},
		{"not base64url", "northwind housing!"},
		{"padded", enc("key:approved-models") + "=="},
		{"no prefix", enc("approved-models")},
		{"another prefix", enc("Key:approved-models")},
		{"a cursor from a list ordered by time", timeCursor},
		{"another spelling of the same bytes", otherSpelling(t, enc("key:a"))},
		{"a key that isn't UTF-8", enc("key:\xff")},
		{"a key with a NUL", enc("key:a\x00b")},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := page.ParseKey(c.cursor); !errors.Is(err, page.ErrInvalid) {
				t.Errorf("ParseKey(%q) = %v, want ErrInvalid", c.cursor, err)
			}
		})
	}
}

// otherSpelling is s with its last character changed to one that decodes to the
// same bytes, which base64 allows when the last character has unused low bits.
func otherSpelling(t *testing.T, s string) string {
	t.Helper()
	want, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	for _, r := range alphabet {
		other := s[:len(s)-1] + string(r)
		if got, err := base64.RawURLEncoding.DecodeString(other); other != s && err == nil && string(got) == string(want) {
			return other
		}
	}
	t.Fatalf("%q has no other spelling", s)
	return ""
}

func TestParseRefusesAKeyCursor(t *testing.T) {
	s := page.KeyCursor{Key: "approved-models"}.String()
	if _, err := page.Parse(s); !errors.Is(err, page.ErrInvalid) {
		t.Errorf("Parse(%q) = %v, want ErrInvalid", s, err)
	}
}
