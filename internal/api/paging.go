package api

import (
	"net/http"

	"github.com/Type-B-Digital/auro/internal/api/generated"
	"github.com/Type-B-Digital/auro/internal/page"
)

// defaultLimit is PageParams' limit when a request sends none (http.tsp). validate
// has already refused any limit outside 1 to 200.
const defaultLimit = 50

// badCursor answers a cursor page.Parse refused. The contract can't refuse one,
// because a cursor is any string to it.
var badCursor = problem(http.StatusBadRequest, typeInvalidRequest, "This cursor didn't come from Auro. Start again from the first page.")

// pageArgs reads a list's cursor and limit. ok is false for a cursor Auro didn't
// write.
func pageArgs(cursor *generated.AuroHttpPageParamsCursor, limit *generated.AuroHttpPageParamsLimit) (after *page.Cursor, n int, ok bool) {
	n = defaultLimit
	if limit != nil {
		n = int(*limit)
	}
	if cursor == nil {
		return nil, n, true
	}
	c, err := page.Parse(*cursor)
	if err != nil {
		return nil, 0, false
	}
	return &c, n, true
}

// keyPageArgs is pageArgs for a list ordered by key (AURO-162). A cursor from a
// list ordered by time is refused like any other cursor Auro didn't write here.
func keyPageArgs(cursor *generated.AuroHttpPageParamsCursor, limit *generated.AuroHttpPageParamsLimit) (after *page.KeyCursor, n int, ok bool) {
	n = defaultLimit
	if limit != nil {
		n = int(*limit)
	}
	if cursor == nil {
		return nil, n, true
	}
	c, err := page.ParseKey(*cursor)
	if err != nil {
		return nil, 0, false
	}
	return &c, n, true
}

// keyIDPageArgs is pageArgs for a list ordered by a key that may be absent, then
// by id (AURO-16). A cursor from a list ordered by time or by key alone is
// refused like any other cursor Auro didn't write here.
func keyIDPageArgs(cursor *generated.AuroHttpPageParamsCursor, limit *generated.AuroHttpPageParamsLimit) (after *page.KeyIDCursor, n int, ok bool) {
	n = defaultLimit
	if limit != nil {
		n = int(*limit)
	}
	if cursor == nil {
		return nil, n, true
	}
	c, err := page.ParseKeyID(*cursor)
	if err != nil {
		return nil, 0, false
	}
	return &c, n, true
}

// nextCursor is a page's nextCursor, absent on the last page.
func nextCursor(c *page.Cursor) *string {
	if c == nil {
		return nil
	}
	s := c.String()
	return &s
}
