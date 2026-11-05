package page_test

import (
	"encoding/base64"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/page"
)

var base64URL = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func TestACursorRoundTrips(t *testing.T) {
	auckland := time.FixedZone("NZDT", 13*60*60)
	for _, at := range []time.Time{
		time.Date(2026, 11, 4, 9, 30, 0, 0, time.UTC),
		time.Date(2026, 11, 4, 22, 30, 0, 123456789, auckland),
		time.Date(2026, 11, 4, 9, 30, 0, 100, time.UTC),
	} {
		id := uuid.Must(uuid.NewV7())
		s := page.Cursor{At: at, ID: id}.String()
		if !base64URL.MatchString(s) {
			t.Errorf("%q isn't base64url without padding", s)
		}
		got, err := page.Parse(s)
		if err != nil {
			t.Fatalf("Parse(%q): %v", s, err)
		}
		if !got.At.Equal(at) || got.At.Location() != time.UTC || got.ID != id {
			t.Errorf("got %v %v, want %v in UTC and %v", got.At, got.ID, at, id)
		}
	}
}

func TestParseRefusesWhatItDidntMake(t *testing.T) {
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	const id = "0195f3a0-0000-7000-8000-000000000001"

	// The control: this one is what String writes, so each case below is refused
	// for the one thing it changes.
	if _, err := page.Parse(enc("2026-11-04T09:30:00Z_" + id)); err != nil {
		t.Fatalf("the control cursor was refused: %v", err)
	}
	for _, c := range []struct{ name, cursor string }{
		{"empty", ""},
		{"not base64url", "northwind housing!"},
		{"padded", enc("2026-11-04T09:30:00Z_"+id) + "=="},
		{"no separator", enc("2026-11-04T09:30:00Z" + id)},
		{"no time", enc("_" + id)},
		{"not a time", enc("yesterday_" + id)},
		{"not a uuid", enc("2026-11-04T09:30:00Z_northwind")},
		{"another zone", enc("2026-11-04T22:30:00+13:00_" + id)},
		{"another uuid spelling", enc("2026-11-04T09:30:00Z_{" + id + "}")},
		{"something else", enc(`{"page":2}`)},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := page.Parse(c.cursor); !errors.Is(err, page.ErrInvalid) {
				t.Errorf("Parse(%q) = %v, want ErrInvalid", c.cursor, err)
			}
		})
	}
}
