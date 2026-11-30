// Package testutil holds test helpers shared across packages.
// It must not import any application package (notes, scripture, ...) to avoid import cycles.
package testutil

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"sync"
	"testing"
)

// Step is one scripted DB response. Steps are consumed in order.
type Step struct {
	Cols []string
	Rows [][]driver.Value
	Err  error
}

// RecordedQuery is a query the code under test sent to the fake.
type RecordedQuery struct {
	SQL  string
	Args []driver.Value
}

// FakeDB is a scripted database/sql driver. It ignores SQL text when choosing
// a response, but records every query and its arguments for assertions.
type FakeDB struct {
	mu      sync.Mutex
	Steps   []Step
	Idx     int
	Queries []RecordedQuery
}

var (
	_ driver.Connector      = (*FakeDB)(nil)
	_ driver.Driver         = (*FakeDB)(nil)
	_ driver.Conn           = (*FakeDB)(nil)
	_ driver.ConnBeginTx    = (*FakeDB)(nil)
	_ driver.QueryerContext = (*FakeDB)(nil)
	_ driver.ExecerContext  = (*FakeDB)(nil)
)

// NewDB returns a *sql.DB backed by a FakeDB scripted with steps.
func NewDB(t *testing.T, steps ...Step) (*sql.DB, *FakeDB) {
	t.Helper()
	f := &FakeDB{Steps: steps}
	db := sql.OpenDB(f)
	t.Cleanup(func() { db.Close() })
	return db, f
}

// AssertAllUsed fails the test if some scripted steps were never consumed,
// which usually means the code under test changed its query sequence.
func (f *FakeDB) AssertAllUsed(t *testing.T) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Idx != len(f.Steps) {
		t.Errorf("consumed %d of %d scripted DB steps", f.Idx, len(f.Steps))
	}
}

// ---- driver plumbing -------------------------------------------------------

func (f *FakeDB) Open(string) (driver.Conn, error)             { return f, nil }
func (f *FakeDB) Connect(context.Context) (driver.Conn, error) { return f, nil }
func (f *FakeDB) Driver() driver.Driver                        { return f }
func (f *FakeDB) Close() error                                 { return nil }
func (f *FakeDB) Prepare(string) (driver.Stmt, error)          { return nil, errors.New("unused") }
func (f *FakeDB) Begin() (driver.Tx, error)                    { return &fakeTx{}, nil }
func (f *FakeDB) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return &fakeTx{}, nil
}

type fakeTx struct{}

func (t *fakeTx) Commit() error   { return nil }
func (t *fakeTx) Rollback() error { return nil }

// record must be called with f.mu held.
func (f *FakeDB) record(query string, named []driver.NamedValue) {
	args := make([]driver.Value, len(named))
	for i, a := range named {
		args[i] = a.Value
	}
	f.Queries = append(f.Queries, RecordedQuery{SQL: query, Args: args})
}

// ExecContext consumes a step if one is scripted (so tests can inject an
// error); otherwise it succeeds with one affected row.
func (f *FakeDB) ExecContext(_ context.Context, query string, named []driver.NamedValue) (driver.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(query, named)
	if f.Idx < len(f.Steps) {
		s := f.Steps[f.Idx]
		f.Idx++
		if s.Err != nil {
			return nil, s.Err
		}
	}
	return driver.RowsAffected(1), nil
}

// QueryContext always consumes a step and fails if none is left.
func (f *FakeDB) QueryContext(_ context.Context, query string, named []driver.NamedValue) (driver.Rows, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(query, named)
	if f.Idx >= len(f.Steps) {
		return nil, errors.New("unexpected query")
	}
	s := f.Steps[f.Idx]
	f.Idx++
	if s.Err != nil {
		return nil, s.Err
	}
	return &fakeRows{cols: s.Cols, rows: s.Rows}, nil
}

type fakeRows struct {
	cols []string
	rows [][]driver.Value
	pos  int
}

func (r *fakeRows) Columns() []string { return r.cols }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.pos >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.pos])
	r.pos++
	return nil
}
