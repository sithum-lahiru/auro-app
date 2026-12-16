package page_test

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Type-B-Digital/auro/internal/page"
)

func TestAKeyIDCursorRoundTrips(t *testing.T) {
	key, empty, colon := "intake-agent", "", "northwind:intake"
	for _, k := range []*string{&key, &empty, &colon, nil} {
		id := uuid.Must(uuid.NewV7())
		s := page.KeyIDCursor{Key: k, ID: id}.String()
		if !base64URL.MatchString(s) {
			t.Errorf("%q isn't base64url without padding", s)
		}
		got, err := page.ParseKeyID(s)
		if err != nil {
			t.Fatalf("ParseKeyID(%q): %v", s, err)
		}
		if got.ID != id || (got.Key == nil) != (k == nil) || (k != nil && *got.Key != *k) {
			t.Errorf("got %v %v, want %v %v", got.Key, got.ID, k, id)
		}
	}
}

func TestParseKeyIDRefusesWhatItDidntMake(t *testing.T) {
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	const id = "0195f3a0-0000-7000-8000-000000000001"

	// The controls: these are what String writes, so each case below is refused
	// for the one thing it changes.
	for _, s := range []string{"kid:" + id, "kid:" + id + ":intake-agent"} {
		if _, err := page.ParseKeyID(enc(s)); err != nil {
			t.Fatalf("the control cursor %q was refused: %v", s, err)
		}
	}
	keyCursor := page.KeyCursor{Key: "intake-agent"}.String()
	timeCursor := page.Cursor{At: time.Date(2026, 1, 12, 9, 30, 0, 0, time.UTC), ID: uuid.MustParse(id)}.String()
	for _, c := range []struct{ name, cursor string }{
		{"empty", ""},
		{"not base64url", "northwind housing!"},
		{"padded", enc("kid:"+id) + "=="},
		{"no prefix", enc(id + ":intake-agent")},
		{"another prefix", enc("Kid:" + id)},
		{"a KeyCursor", keyCursor},
		{"a Cursor", timeCursor},
		{"no id", enc("kid:")},
		{"not a uuid", enc("kid:intake-agent")},
		{"not a uuid, with a key", enc("kid:northwind:intake-agent")},
		{"another uuid spelling", enc("kid:{" + id + "}")},
		{"another spelling of the same bytes", otherSpelling(t, enc("kid:"+id+":ab"))},
		{"a key that isn't UTF-8", enc("kid:" + id + ":\xff")},
		{"a key with a NUL", enc("kid:" + id + ":a\x00b")},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := page.ParseKeyID(c.cursor); !errors.Is(err, page.ErrInvalid) {
				t.Errorf("ParseKeyID(%q) = %v, want ErrInvalid", c.cursor, err)
			}
		})
	}
}

func TestTheOtherCursorsRefuseAKeyIDCursor(t *testing.T) {
	key := "intake-agent"
	s := page.KeyIDCursor{Key: &key, ID: uuid.Must(uuid.NewV7())}.String()
	if _, err := page.Parse(s); !errors.Is(err, page.ErrInvalid) {
		t.Errorf("Parse(%q) = %v, want ErrInvalid", s, err)
	}
	if _, err := page.ParseKey(s); !errors.Is(err, page.ErrInvalid) {
		t.Errorf("ParseKey(%q) = %v, want ErrInvalid", s, err)
	}
}
