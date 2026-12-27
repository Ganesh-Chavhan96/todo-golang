package sqlitex_test

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	authmigrations "github.com/Ganesh-Chavhan96/todo-golang/internal/auth/store/migrations"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	todomigrations "github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store/migrations"
)

func open(t *testing.T, name string) *sqlitex.DB {
	t.Helper()
	db, err := sqlitex.Open(t.Context(), filepath.Join(t.TempDir(), name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}

func openMigrated(t *testing.T, fsys fs.FS) *sqlitex.DB {
	t.Helper()
	db := open(t, "test.db")
	if err := sqlitex.Migrate(t.Context(), db.Write, fsys); err != nil {
		t.Fatal(err)
	}
	return db
}

func count(t *testing.T, db *sql.DB, query string) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(t.Context(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMigrate(t *testing.T) {
	tests := []struct {
		name   string
		fsys   fs.FS
		tables []string
	}{
		{"auth", authmigrations.FS, []string{"users", "refresh_tokens"}},
		{"todo", todomigrations.FS, []string{
			"projects", "project_members", "invitations", "todos", "subtasks", "outbox", "activity",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openMigrated(t, tt.fsys)
			// A second run has nothing to apply.
			if err := sqlitex.Migrate(t.Context(), db.Write, tt.fsys); err != nil {
				t.Fatal(err)
			}
			for _, table := range tt.tables {
				count(t, db.Read, "SELECT count(*) FROM "+table)
			}
		})
	}
}

func TestPragmas(t *testing.T) {
	ctx := t.Context()
	db := open(t, "pragmas.db")

	check := func(name string, conn *sql.Conn, pragma, want string) {
		var got string
		if err := conn.QueryRowContext(ctx, "PRAGMA "+pragma).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s: %s = %s, want %s", name, pragma, got, want)
		}
	}
	hold := func(pool *sql.DB, n int) []*sql.Conn {
		conns := make([]*sql.Conn, n)
		for i := range conns {
			c, err := pool.Conn(ctx)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = c.Close() })
			conns[i] = c
		}
		return conns
	}

	if got := db.Write.Stats().MaxOpenConnections; got != 1 {
		t.Errorf("writer connections = %d, want 1", got)
	}
	writer := hold(db.Write, 1)[0]
	check("writer", writer, "foreign_keys", "1")
	check("writer", writer, "busy_timeout", "5000")
	check("writer", writer, "journal_mode", "wal")
	check("writer", writer, "synchronous", "1") // NORMAL

	readConns := max(4, runtime.GOMAXPROCS(0))
	if got := db.Read.Stats().MaxOpenConnections; got != readConns {
		t.Errorf("reader connections = %d, want %d", got, readConns)
	}
	// All are held at once, so each is a different connection.
	for _, reader := range hold(db.Read, readConns) {
		check("reader", reader, "foreign_keys", "1")
		check("reader", reader, "busy_timeout", "5000")
		check("reader", reader, "query_only", "1")
		check("reader", reader, "journal_mode", "wal")
		check("reader", reader, "synchronous", "1")
	}
}

func TestReaderRejectsWrites(t *testing.T) {
	ctx := t.Context()
	db := open(t, "ro.db")
	if _, err := db.Write.ExecContext(ctx, "CREATE TABLE t (a INTEGER)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Read.ExecContext(ctx, "INSERT INTO t VALUES (1)"); err == nil {
		t.Error("insert through the reader succeeded")
	}
	// mode=ro holds even if a caller turns query_only off.
	conn, err := db.Read.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.ExecContext(ctx, "PRAGMA query_only = 0"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, "INSERT INTO t VALUES (1)"); err == nil {
		t.Error("insert succeeded with query_only off")
	}
}

func TestForeignKeyViolation(t *testing.T) {
	db := openMigrated(t, authmigrations.FS)
	_, err := db.Write.ExecContext(t.Context(),
		`INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, expires_at, created_at)
		VALUES ('1', 'no-such-user', 'f', 'h', 'e', 'c')`)
	if err == nil || !strings.Contains(err.Error(), "FOREIGN KEY") {
		t.Errorf("error = %v, want a foreign key violation", err)
	}
}

func TestOpenSpecialPath(t *testing.T) {
	name := "a b #1 100%.db"
	db := open(t, name)
	var file string
	if err := db.Write.QueryRowContext(t.Context(),
		"SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&file); err != nil {
		t.Fatal(err)
	}
	if got := filepath.Base(file); got != name {
		t.Errorf("database file = %q, want %q", got, name)
	}
}

func TestOpenFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "no-such-dir", "x.db")
	if db, err := sqlitex.Open(t.Context(), path); err == nil {
		_ = db.Close()
		t.Error("want an error")
	}
}

func TestWithTx(t *testing.T) {
	ctx := t.Context()
	db := open(t, "tx.db")
	if _, err := db.Write.ExecContext(ctx, "CREATE TABLE t (a INTEGER)"); err != nil {
		t.Fatal(err)
	}
	insert := func(ctx context.Context, result error) error {
		return sqlitex.WithTx(ctx, db.Write, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, "INSERT INTO t VALUES (1)"); err != nil {
				return err
			}
			return result
		})
	}

	if err := insert(ctx, nil); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	if err := insert(ctx, boom); !errors.Is(err, boom) {
		t.Errorf("error = %v, want boom", err)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic was swallowed")
			}
		}()
		_ = sqlitex.WithTx(ctx, db.Write, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, "INSERT INTO t VALUES (1)"); err != nil {
				t.Fatal(err)
			}
			panic("boom")
		})
	}()

	// Only the committed row is left, and the writer connection is free again.
	if n := count(t, db.Write, "SELECT count(*) FROM t"); n != 1 {
		t.Errorf("rows = %d, want 1", n)
	}
}

// A transaction that waits for its turn must give up when its context is done,
// and leave the writer usable.
func TestWithTxQueue(t *testing.T) {
	db := open(t, "queue.db")
	held, release := make(chan struct{}), make(chan struct{})
	done := make(chan error)
	go func() {
		done <- sqlitex.WithTx(context.Background(), db.Write, func(*sql.Tx) error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	err := sqlitex.WithTx(ctx, db.Write, func(*sql.Tx) error {
		t.Error("ran while another transaction was open")
		return nil
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want DeadlineExceeded", err)
	}

	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := sqlitex.WithTx(t.Context(), db.Write, func(*sql.Tx) error { return nil }); err != nil {
		t.Error(err)
	}
}

func TestFormatTime(t *testing.T) {
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		in   time.Time
		want string
	}{
		{base, "2026-01-02T03:04:05.000000Z"},
		{base.Add(time.Microsecond), "2026-01-02T03:04:05.000001Z"},
		{base.Add(100 * time.Millisecond), "2026-01-02T03:04:05.100000Z"},
		{base.Add(999999999), "2026-01-02T03:04:05.999999Z"},
		{base.Add(time.Second), "2026-01-02T03:04:06.000000Z"},
		{base.Add(2 * time.Second).In(time.FixedZone("IST", 19800)), "2026-01-02T03:04:07.000000Z"},
	}
	var got []string
	for _, tt := range tests { // in chronological order
		s := sqlitex.FormatTime(tt.in)
		if s != tt.want {
			t.Errorf("FormatTime(%v) = %s, want %s", tt.in, s, tt.want)
		}
		got = append(got, s)

		parsed, err := sqlitex.ParseTime(s)
		if err != nil {
			t.Fatal(err)
		}
		if !parsed.Equal(tt.in.Truncate(time.Microsecond)) || parsed.Location() != time.UTC {
			t.Errorf("ParseTime(%s) = %v, want %v in UTC", s, parsed, tt.in)
		}
	}
	if !slices.IsSorted(got) {
		t.Errorf("text order is not time order: %v", got)
	}
}

func TestParseTimeRejects(t *testing.T) {
	for _, s := range []string{
		"",
		"2026-01-02T03:04:05Z",
		"2026-01-02T03:04:05.123Z",
		"2026-01-02T03:04:05.1234567Z",
		"2026-01-02T03:04:05,000000Z",
		"2026-01-02T3:04:05.000000Z",
		"2026-01-02T03:04:05.000000+00:00",
		"2026-01-02 03:04:05.000000Z",
	} {
		if _, err := sqlitex.ParseTime(s); err == nil {
			t.Errorf("ParseTime(%q) succeeded", s)
		}
	}
}

// A writer transaction must hold the write lock from the start, before its
// first statement, so that it can't fail later when it upgrades from a read.
func TestWriterTxIsImmediate(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "lock.db")
	db, err := sqlitex.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	// A second connection with no busy timeout, so a held lock fails at once.
	other, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close() }()
	other.SetMaxOpenConns(1)

	tx, err := db.Write.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := other.ExecContext(ctx, "BEGIN IMMEDIATE"); err == nil {
		t.Fatal("a second writer started during a writer transaction")
	} else if !strings.Contains(err.Error(), "SQLITE_BUSY") {
		t.Fatalf("error = %v, want SQLITE_BUSY", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err := other.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		t.Errorf("the lock is still held after rollback: %v", err)
	}
}

// holdWriter runs a transaction that stays open until the returned function is
// called, which waits for it to end.
func holdWriter(t *testing.T, db *sql.DB) (release func()) {
	t.Helper()
	held, free := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- sqlitex.WithTx(context.Background(), db, func(*sql.Tx) error {
			close(held)
			<-free
			return nil
		})
	}()
	<-held
	return func() {
		close(free)
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}

// writerIsFree fails, rather than hangs, if the writer's turn was not released.
func writerIsFree(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := sqlitex.WithTx(ctx, db, func(*sql.Tx) error { return nil }); err != nil {
		t.Fatalf("the writer is not free: %v", err)
	}
}

func TestWithTxConcurrentWriters(t *testing.T) {
	const writers, writes = 50, 10
	db := open(t, "concurrent.db")
	if _, err := db.Write.ExecContext(t.Context(), "CREATE TABLE t (a INTEGER)"); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for range writers {
		group.Go(func() {
			for range writes {
				err := sqlitex.WithTx(t.Context(), db.Write, func(tx *sql.Tx) error {
					// A read before the write, which a deferred transaction
					// could fail to upgrade.
					var n int
					if err := tx.QueryRowContext(t.Context(), "SELECT count(*) FROM t").Scan(&n); err != nil {
						return err
					}
					_, err := tx.ExecContext(t.Context(), "INSERT INTO t VALUES (?)", n)
					return err
				})
				if err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	group.Wait()

	const want = writers * writes
	if n := count(t, db.Read, "SELECT count(*) FROM t"); n != want {
		t.Errorf("rows = %d, want %d", n, want)
	}
	if n := count(t, db.Read, "SELECT count(DISTINCT a) FROM t"); n != want {
		t.Errorf("distinct values = %d, want %d: transactions overlapped", n, want)
	}
}

// waitForQueued returns once n calls of WithTx are blocked waiting for their
// turn. The runtime reports a goroutine in the select state only after it has
// joined the channel's queue, so no sleep is needed.
func waitForQueued(t *testing.T, n int) {
	t.Helper()
	buf := make([]byte, 1<<20)
	deadline := time.Now().Add(5 * time.Second)
	for {
		queued := 0
		for g := range strings.SplitSeq(string(buf[:runtime.Stack(buf, true)]), "\n\n") {
			header, frames, _ := strings.Cut(g, "\n")
			if strings.Contains(header, "[select") && strings.Contains(frames, "platform/sqlitex.WithTx(") {
				queued++
			}
		}
		if queued == n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("queued transactions = %d, want %d", queued, n)
		}
		runtime.Gosched()
	}
}

func TestWithTxStartsInCallOrder(t *testing.T) {
	const waiters = 8
	db := open(t, "order.db")
	release := holdWriter(t, db.Write)

	var group sync.WaitGroup
	order := make(chan int, waiters)
	for i := range waiters {
		group.Go(func() {
			err := sqlitex.WithTx(t.Context(), db.Write, func(*sql.Tx) error {
				order <- i
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		})
		waitForQueued(t, i+1)
	}
	release()
	group.Wait()
	close(order)

	var got []int
	for i := range order {
		got = append(got, i)
	}
	if len(got) != waiters || !slices.IsSorted(got) {
		t.Errorf("start order = %v, want the call order", got)
	}
}

func TestWithTxCancelledWaiterLeavesTheQueue(t *testing.T) {
	db := open(t, "cancel.db")
	release := holdWriter(t, db.Write)

	ctx, cancel := context.WithCancel(t.Context())
	cancelled := make(chan error, 1)
	go func() {
		cancelled <- sqlitex.WithTx(ctx, db.Write, func(*sql.Tx) error {
			t.Error("the cancelled transaction ran")
			return nil
		})
	}()
	time.Sleep(50 * time.Millisecond)
	// A second caller waits behind the one that gives up.
	next := make(chan error, 1)
	go func() {
		next <- sqlitex.WithTx(t.Context(), db.Write, func(*sql.Tx) error { return nil })
	}()
	time.Sleep(50 * time.Millisecond)

	cancel()
	select {
	case err := <-cancelled:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled caller is still waiting")
	}
	release()
	select {
	case err := <-next:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the next writer is blocked")
	}
	writerIsFree(t, db.Write)
}

func TestWithTxReleasesTheWriter(t *testing.T) {
	db := open(t, "release.db")

	boom := errors.New("boom")
	if err := sqlitex.WithTx(t.Context(), db.Write, func(*sql.Tx) error { return boom }); !errors.Is(err, boom) {
		t.Errorf("error = %v, want boom", err)
	}
	writerIsFree(t, db.Write)

	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic was swallowed")
			}
		}()
		_ = sqlitex.WithTx(t.Context(), db.Write, func(*sql.Tx) error { panic("boom") })
	}()
	writerIsFree(t, db.Write)

	// With a done context a call may take its turn and then fail to begin.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for range 100 {
		err := sqlitex.WithTx(ctx, db.Write, func(*sql.Tx) error { return nil })
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want Canceled", err)
		}
	}
	writerIsFree(t, db.Write)
}

// A nested call is not allowed. It can't get a turn, so it ends only when its
// context does, and must leave the writer usable.
func TestWithTxNestedEndsWithItsContext(t *testing.T) {
	db := open(t, "nested.db")
	err := sqlitex.WithTx(t.Context(), db.Write, func(*sql.Tx) error {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		return sqlitex.WithTx(ctx, db.Write, func(*sql.Tx) error {
			t.Error("the nested transaction ran")
			return nil
		})
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want DeadlineExceeded", err)
	}
	writerIsFree(t, db.Write)
}
