package cursor

import (
	"cmp"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
)

type row struct {
	id  string
	due *string // nil is NULL
}

// compareRows orders like (due_date IS NULL, due_date, id).
func compareRows(a, b row) int {
	switch {
	case a.due == nil && b.due != nil:
		return 1
	case a.due != nil && b.due == nil:
		return -1
	case a.due != nil && *a.due != *b.due:
		return cmp.Compare(*a.due, *b.due)
	}
	return cmp.Compare(a.id, b.id)
}

func TestKeysetPaging(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // G404: a repeatable data set
	var random []row
	for range 1000 {
		// Random IDs, so that the insert order is not the ID order.
		x := row{id: fmt.Sprintf("%08x-%08x", r.Uint32(), r.Uint32())}
		if r.IntN(4) != 0 {
			due := fmt.Sprintf("2026-01-%02d", 1+r.IntN(28))
			x.due = &due
		}
		random = append(random, x)
	}

	d1, d2 := "2026-01-01", "2026-01-02"
	// Pages of 2 split a run of equal dates and a run of NULLs.
	fixture := []row{{"f", nil}, {"b", &d2}, {"e", nil}, {"c", &d1}, {"a", &d2}, {"g", nil}, {"d", &d1}}

	for name, tc := range map[string]struct {
		rows  []row
		limit int
		want  []string // nil to use compareRows
	}{
		"fixture": {rows: fixture, limit: 2, want: []string{"c", "d", "a", "b", "e", "f", "g"}},
		"random":  {rows: random, limit: 7},
	} {
		t.Run(name, func(t *testing.T) {
			want := tc.want
			if want == nil {
				for _, x := range slices.SortedFunc(slices.Values(tc.rows), compareRows) {
					want = append(want, x.id)
				}
			}
			got := pageAll(t, tc.rows, tc.limit)
			if !slices.Equal(got, want) {
				t.Errorf("paged %d IDs, want %d in order\ngot  %v\nwant %v", len(got), len(want), got, want)
			}
		})
	}
}

// pageAll stores rows in a new database and reads them back page by page,
// passing the position from page to page only through cursors.
func pageAll(t *testing.T, rows []row, limit int) []string {
	t.Helper()
	ctx := t.Context()
	db, err := sqlitex.Open(ctx, filepath.Join(t.TempDir(), "paging.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := db.Write.ExecContext(ctx, `CREATE TABLE t (id TEXT PRIMARY KEY, due_date TEXT)`); err != nil {
		t.Fatal(err)
	}
	err = sqlitex.WithTx(ctx, db.Write, func(tx *sql.Tx) error {
		for _, x := range rows {
			if _, err := tx.ExecContext(ctx, `INSERT INTO t (id, due_date) VALUES (?, ?)`, x.id, x.due); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	c := newCodec(t, keyV1)
	filter := map[string]any{"list": "t"}
	var ids []string
	token := ""
	// The bound stops a cursor that does not advance.
	for range len(rows) + 1 {
		where, args := "1", []any{}
		if token != "" {
			var due *string
			var id string
			if err := c.Decode(token, "due_date", filter, &due, &id); err != nil {
				t.Fatal(err)
			}
			if due == nil {
				where, args = "due_date IS NULL AND id > ?", []any{id}
			} else {
				where, args = "due_date > ? OR (due_date = ? AND id > ?) OR due_date IS NULL", []any{*due, *due, id}
			}
		}
		page := queryPage(t, db.Read, where, append(args, limit+1))
		more := len(page) > limit
		page = page[:min(len(page), limit)]
		for _, x := range page {
			ids = append(ids, x.id)
		}
		if !more {
			return ids
		}
		last := page[len(page)-1]
		token = encode(t, c, "due_date", filter, last.due, last.id)
	}
	t.Fatal("paging did not end")
	return nil
}

func queryPage(t *testing.T, db *sql.DB, where string, args []any) []row {
	t.Helper()
	// where is one of the constant conditions in pageAll.
	query := "SELECT id, due_date FROM t WHERE " + where + " ORDER BY (due_date IS NULL), due_date, id LIMIT ?" //nolint:gosec // G202
	res, err := db.QueryContext(t.Context(), query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Close() }()
	var page []row
	for res.Next() {
		var x row
		if err := res.Scan(&x.id, &x.due); err != nil {
			t.Fatal(err)
		}
		page = append(page, x)
	}
	if err := res.Err(); err != nil {
		t.Fatal(err)
	}
	return page
}
