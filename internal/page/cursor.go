// Package page holds the cursors the API's lists page by (ADR-030). A cursor is a
// value that crosses the layers: the handler parses the query's string into one,
// an area takes and returns it, and only the handler calls Parse and String.
package page

import (
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrInvalid is any cursor this package didn't make. The API answers it with a
// 400 Problem.
var ErrInvalid = errors.New("page: invalid cursor")

// Cursor is the position after the last item of a page ordered by (at, id),
// newest first. A list ordered by something else adds its own type here.
type Cursor struct {
	At time.Time
	ID uuid.UUID
}

// String is the opaque form a client passes back as cursor: base64url without
// padding of the instant in UTC, RFC 3339 with nanoseconds, then "_", then the id.
func (c Cursor) String() string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.At.UTC().Format(time.RFC3339Nano) + "_" + c.ID.String()))
}

// Parse reads a cursor String made. Anything else is ErrInvalid, including a
// cursor whose parts parse but which String would have written differently, so
// there is exactly one spelling of each position.
func Parse(s string) (Cursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Cursor{}, ErrInvalid
	}
	at, id, ok := strings.Cut(string(raw), "_")
	if !ok {
		return Cursor{}, ErrInvalid
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return Cursor{}, ErrInvalid
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return Cursor{}, ErrInvalid
	}
	c := Cursor{At: t.UTC(), ID: u}
	if c.String() != s {
		return Cursor{}, ErrInvalid
	}
	return c, nil
}
