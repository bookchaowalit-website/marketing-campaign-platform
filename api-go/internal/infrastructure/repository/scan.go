package repository

import (
	"context"
	"database/sql"
	"strings"
)

// rowScanner is what *sql.Row and *sql.Rows have in common, so one function can
// scan a row whether it was read alone or in a list.
type rowScanner interface {
	Scan(dest ...any) error
}

// queryRows runs a query, scans every row with scan and returns them. The result
// is an empty, non-nil slice when no row matches; a failed query or scan returns
// nil and the error; an error that ends the read early comes back from rows.Err
// together with the rows read so far.
func queryRows[T any](ctx context.Context, db *sql.DB, scan func(rowScanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return collectRows(rows, scan)
}

// collectRows scans the rows of an open result; the caller closes it.
func collectRows[T any](rows *sql.Rows, scan func(rowScanner) (T, error)) ([]T, error) {
	items := make([]T, 0)
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}

	return items, rows.Err()
}

// prefixColumns writes a column list ("id, name") for a table alias ("o.id, o.name").
func prefixColumns(prefix, columns string) string {
	names := strings.Split(columns, ", ")
	for i, name := range names {
		names[i] = prefix + name
	}
	return strings.Join(names, ", ")
}
