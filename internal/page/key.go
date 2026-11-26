package page

import (
	"encoding/base64"
	"strings"
	"unicode/utf8"
)

// keyPrefix marks a KeyCursor, so a list ordered by key refuses a Cursor, whose
// text starts with a time, and a list ordered by (at, id) refuses a KeyCursor.
const keyPrefix = "key:"

// KeyCursor is the position after the last item of a page ordered by key,
// ascending (AURO-162). It sets no length limit, because a registry key has none,
// and a limit would stop a list paging past a long key.
type KeyCursor struct {
	Key string
}

// String is the opaque form a client passes back as cursor: base64url without
// padding of "key:" and the key.
func (c KeyCursor) String() string {
	return base64.RawURLEncoding.EncodeToString([]byte(keyPrefix + c.Key))
}

// ParseKey reads a cursor KeyCursor.String made, an empty key included, since a
// registry key may be the empty string and a page can end on it. Anything else
// is ErrInvalid, including a Cursor from a list ordered by time, and a key
// Postgres can't hold as text: invalid UTF-8 or a NUL, which no real page ends on.
func ParseKey(s string) (KeyCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return KeyCursor{}, ErrInvalid
	}
	key, ok := strings.CutPrefix(string(raw), keyPrefix)
	// The re-encode check below refuses a cursor with no prefix too, so no test
	// fails if !ok goes. It stays as the plain statement of what's refused.
	if !ok || !utf8.ValidString(key) || strings.ContainsRune(key, 0) {
		return KeyCursor{}, ErrInvalid
	}
	c := KeyCursor{Key: key}
	if c.String() != s {
		return KeyCursor{}, ErrInvalid
	}
	return c, nil
}
