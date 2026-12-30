package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
)

// A tiny database/sql driver for repository tests: it plays back scripted
// answers, one per query, and records the SQL text (white space collapsed) and
// the arguments of every call. It needs no server and no new dependency.

type fakeCall struct {
	query string
	args  []any
}

// fakeReply is the answer to one query.
type fakeReply struct {
	rows    [][]driver.Value
	err     error // the query itself fails
	rowsErr error // the result stops with this error after the last row
}

type fakeDB struct {
	t       *testing.T
	mu      sync.Mutex
	replies []fakeReply
	calls   []fakeCall
}

// newFakeDB opens a *sql.DB whose queries are answered by the replies given.
func newFakeDB(t *testing.T, replies ...fakeReply) (*sql.DB, *fakeDB) {
	t.Helper()
	f := &fakeDB{t: t, replies: replies}
	db := sql.OpenDB(fakeConnector{f})
	t.Cleanup(func() { _ = db.Close() })
	return db, f
}

func (f *fakeDB) next(query string, args []driver.NamedValue) (fakeReply, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	values := make([]any, len(args))
	for i, a := range args {
		values[i] = a.Value
	}
	f.calls = append(f.calls, fakeCall{query: strings.Join(strings.Fields(query), " "), args: values})
	if len(f.replies) == 0 {
		return fakeReply{}, fmt.Errorf("fakeDB: no reply left for %q", query)
	}
	reply := f.replies[0]
	f.replies = f.replies[1:]
	return reply, reply.err
}

type fakeConnector struct{ f *fakeDB }

func (c fakeConnector) Connect(context.Context) (driver.Conn, error) { return fakeConn{c.f}, nil }
func (c fakeConnector) Driver() driver.Driver                        { return fakeDriver{} }

type fakeDriver struct{}

func (fakeDriver) Open(string) (driver.Conn, error) { return nil, fmt.Errorf("use sql.OpenDB") }

type fakeConn struct{ f *fakeDB }

func (fakeConn) Prepare(string) (driver.Stmt, error) { return nil, fmt.Errorf("fakeDB: no prepare") }
func (fakeConn) Close() error                        { return nil }
func (fakeConn) Begin() (driver.Tx, error)           { return nil, fmt.Errorf("fakeDB: no transactions") }

func (c fakeConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	reply, err := c.f.next(query, args)
	if err != nil {
		return nil, err
	}
	return &fakeRows{reply: reply}, nil
}

func (c fakeConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	reply, err := c.f.next(query, args)
	if err != nil {
		return nil, err
	}
	return driver.RowsAffected(len(reply.rows)), nil
}

type fakeRows struct {
	reply fakeReply
	pos   int
}

func (r *fakeRows) Columns() []string {
	width := 0
	if len(r.reply.rows) > 0 {
		width = len(r.reply.rows[0])
	}
	columns := make([]string, width)
	for i := range columns {
		columns[i] = fmt.Sprintf("c%d", i)
	}
	return columns
}

func (r *fakeRows) Close() error { return nil }

func (r *fakeRows) Next(dest []driver.Value) error {
	if r.pos >= len(r.reply.rows) {
		if r.reply.rowsErr != nil {
			return r.reply.rowsErr
		}
		return io.EOF
	}
	copy(dest, r.reply.rows[r.pos])
	r.pos++
	return nil
}
