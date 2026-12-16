package page

import (
	"encoding/base64"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// keyIDPrefix marks a KeyIDCursor, so a list ordered by key, then id refuses a
// KeyCursor and a Cursor, and the lists they page refuse a KeyIDCursor.
const keyIDPrefix = "kid:"

// KeyIDCursor is the position after the last item of a page ordered by a key
// that may be absent, then by id, with the keyless rows last (AURO-16). Key is
// nil once the page has reached the keyless rows.
type KeyIDCursor struct {
	Key *string
	ID  uuid.UUID
}

// String is the opaque form a client passes back as cursor: base64url without
// padding of "kid:" and the id, then ":" and the key when there is one. The id
// comes first because it has a fixed form, so a key may hold a ":".
func (c KeyIDCursor) String() string {
	s := keyIDPrefix + c.ID.String()
	if c.Key != nil {
		s += ":" + *c.Key
	}
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}

// ParseKeyID reads a cursor KeyIDCursor.String made, an empty key included.
// Anything else is ErrInvalid, including a KeyCursor, a Cursor, and a key
// Postgres can't hold as text, as for ParseKey.
func ParseKeyID(s string) (KeyIDCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return KeyIDCursor{}, ErrInvalid
	}
	rest, ok := strings.CutPrefix(string(raw), keyIDPrefix)
	if !ok {
		return KeyIDCursor{}, ErrInvalid
	}
	id, key, hasKey := strings.Cut(rest, ":")
	u, err := uuid.Parse(id)
	if err != nil || !utf8.ValidString(key) || strings.ContainsRune(key, 0) {
		return KeyIDCursor{}, ErrInvalid
	}
	c := KeyIDCursor{ID: u}
	if hasKey {
		c.Key = &key
	}
	if c.String() != s {
		return KeyIDCursor{}, ErrInvalid
	}
	return c, nil
}
