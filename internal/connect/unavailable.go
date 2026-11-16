package connect

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// ErrUnavailable marks a database error that a later attempt can get past: the
// database didn't answer, or answered that it can't serve the statement now. The
// API answers it 503, so Connect tries again on its next tick. Any other database
// error, such as a missing grant or a broken constraint, is a fault that retrying
// won't fix, so it isn't marked and the API answers 500.
var ErrUnavailable = errors.New("connect: the database is unavailable")

// unavailable marks err with ErrUnavailable when it's a database error worth
// retrying. A refusal, or an error from a statement Postgres refused for a lasting
// reason, comes back as it was.
func unavailable(err error) error {
	if err == nil || refusal(err) {
		return err
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && !retryable(pg.Code) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrUnavailable, err)
}

func refusal(err error) bool {
	return errors.Is(err, ErrNotFound) || errors.Is(err, ErrNotRunning) ||
		errors.Is(err, ErrWrongKind) || errors.Is(err, ErrRunInProgress) ||
		errors.Is(err, ErrEmptyCatalogue) || errors.Is(err, ErrRetired)
}

// retryable is true for the SQLSTATE classes that say "not now": a lost
// connection (08), a conflict with another transaction (40), the server short of
// resources (53), and a shutdown, crash or cancelled statement (57).
func retryable(code string) bool {
	if len(code) < 2 {
		return false
	}
	switch code[:2] {
	case "08", "40", "53", "57":
		return true
	}
	return false
}
