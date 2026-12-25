package httptransport

// Harder concurrency tests of the board: renumbering while todos cross columns
// (AC-18.4), move against trash, and inserts between two pages (AC-19.7).

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"

	todoapi "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/openapi/todo"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
)

func (b liveBoard) createIn(title, status, due string) string {
	return request[todoapi.Todo](b, "POST", todosPath,
		fmt.Sprintf(`{"title":%q,"status":%q,"due_date":%s}`, title, status, due), http.StatusCreated).Id
}

// Movers put todos next to one anchor per column, which closes the gap there
// again and again. The outbox has the order of the commits, so replaying it
// gives the only correct order of every column.
func TestConcurrentMovesAcrossColumnsRenumber(t *testing.T) {
	const todos, movers, moves, creates = 12, 6, 40, 15
	statuses := []string{"pending", "in_progress", "done"}
	b := newLiveBoard(t)
	anchors := map[string]string{}
	want := map[string][]string{}
	for _, s := range statuses {
		anchors[s] = b.createIn("anchor", s, "null")
		want[s] = []string{anchors[s]}
	}
	ids := make([]string, todos)
	for i := range ids {
		ids[i] = b.createIn(fmt.Sprint(i), "pending", "null")
		want["pending"] = append(want["pending"], ids[i])
	}
	var start int64
	if err := b.db.Read.QueryRowContext(t.Context(), "SELECT MAX(rowid) FROM outbox").Scan(&start); err != nil {
		t.Fatal(err)
	}

	var made atomic.Int64
	together(movers+1, func(m int) {
		r := rand.New(rand.NewPCG(2, uint64(m))) //nolint:gosec // a repeatable test
		if m == movers {
			for i := range creates {
				b.createIn(fmt.Sprint("new ", i), statuses[r.IntN(3)], "null")
				made.Add(1)
			}
			return
		}
		for range moves {
			s := statuses[r.IntN(3)]
			ref := map[string]string{"pending": "before_id", "in_progress": "after_id"}[s]
			body := fmt.Sprintf(`{"status":%q}`, s) // done: to the end
			if ref != "" {
				body = fmt.Sprintf(`{"status":%q,%q:%q}`, s, ref, anchors[s])
			}
			request[todoapi.Todo](b, "POST", "/api/v1/todos/"+ids[r.IntN(todos)]+"/move", body, http.StatusOK)
		}
	})

	rows, err := b.db.Read.QueryContext(t.Context(),
		"SELECT type, payload FROM outbox WHERE rowid > ? ORDER BY rowid", start)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	moved := map[string]int64{}
	at := map[string]string{}
	for _, id := range ids {
		at[id] = "pending"
	}
	for rows.Next() {
		var typ, payload string
		if err := rows.Scan(&typ, &payload); err != nil {
			t.Fatal(err)
		}
		var e struct {
			Data struct {
				TodoID   string `json:"todo_id"`
				Status   string `json:"status"`
				Previous string `json:"previous_status"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(payload), &e); err != nil {
			t.Fatal(err)
		}
		id, s := e.Data.TodoID, e.Data.Status
		if id == "" || s == "" {
			t.Fatalf("%s: %s", typ, payload)
		}
		if typ == "TodoMoved" {
			if e.Data.Previous != at[id] {
				t.Fatalf("previous_status %s, want %s", e.Data.Previous, at[id])
			}
			moved[id]++
			want[e.Data.Previous] = slices.DeleteFunc(want[e.Data.Previous], func(x string) bool { return x == id })
		}
		at[id] = s
		i := len(want[s])
		if typ == "TodoMoved" && s != "done" {
			i = slices.Index(want[s], anchors[s])
			if s == "in_progress" {
				i++
			}
		}
		want[s] = slices.Insert(want[s], i, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	total := int64(0)
	for _, n := range moved {
		total += n
	}
	if total != movers*moves {
		t.Errorf("%d TodoMoved events, want %d", total, movers*moves)
	}
	listed := 0
	renumbered := false
	for _, s := range statuses {
		col := b.readAll("status="+s, 4)
		got := make([]string, len(col))
		for i, todo := range col {
			got[i] = todo.Id
			if i > 0 && todo.Position <= col[i-1].Position {
				t.Errorf("%s: position %d follows %d", s, todo.Position, col[i-1].Position)
			}
			if slices.Contains(ids, todo.Id) && todo.Version != 1+moved[todo.Id] {
				t.Errorf("version %d after %d moves", todo.Version, moved[todo.Id])
			}
			if todo.Id == anchors[s] {
				renumbered = renumbered || todo.Position != 1024
				if todo.Version != 1 {
					t.Errorf("anchor version %d", todo.Version)
				}
			}
		}
		listed += len(got)
		if !slices.Equal(got, want[s]) {
			t.Errorf("%s order\n got %v\nwant %v", s, got, want[s])
		}
	}
	if n := 3 + todos + int(made.Load()); listed != n {
		t.Errorf("%d todos listed, want %d", listed, n)
	}
	if !renumbered {
		t.Error("no column was renumbered")
	}
}

func TestConcurrentMoveAndTrash(t *testing.T) {
	b := newLiveBoard(t)
	for i := range 30 {
		x, ref := b.createIn("x", "pending", "null"), b.createIn("ref", "done", "null")
		// Both the moved todo and the referenced one are trashed during the move.
		victim := []string{x, ref}[i%2]
		var move, trash int
		together(2, func(g int) {
			if g == 0 {
				move = b.do("POST", "/api/v1/todos/"+x+"/move", `{"status":"done","before_id":"`+ref+`"}`).Code
				return
			}
			trash = b.do("DELETE", "/api/v1/todos/"+victim, "").Code
		})
		refused := []int{http.StatusNotFound, http.StatusBadRequest}[i%2]
		if trash != http.StatusNoContent || move != http.StatusOK && move != refused {
			t.Fatalf("move %d, trash %d", move, trash)
		}
		if w := b.do("GET", "/api/v1/todos/"+victim, ""); w.Code != http.StatusNotFound {
			t.Fatalf("trashed todo: %d", w.Code)
		}
		var moves, late int
		if err := b.db.Read.QueryRowContext(t.Context(),
			`SELECT COUNT(*), COUNT(*) FILTER (WHERE rowid > (SELECT rowid FROM outbox
				WHERE type = 'TodoTrashed' AND instr(payload, ?) > 0))
			 FROM outbox WHERE type = 'TodoMoved' AND instr(payload, ?) > 0`, victim, x).Scan(&moves, &late); err != nil {
			t.Fatal(err)
		}
		if moved := move == http.StatusOK; moved != (moves == 1) || victim == x && late != 0 {
			t.Fatalf("move %d with %d events, %d after the trash", move, moves, late)
		}
	}
}

// Inserts in every column and around every sort key land between two pages.
func TestInsertsBetweenPages(t *testing.T) {
	statuses := []string{"pending", "in_progress", "done"}
	dues := []string{`"2027-01-01T00:00:00Z"`, `"2027-01-15T17:00:00Z"`, `"2027-02-01T00:00:00Z"`, "null"}
	for _, query := range []string{
		"sort=" + string(model.TodoSortPosition), "sort=position&status=in_progress",
		"sort=due_date", "sort=created_at", "sort=due_date&status=done",
	} {
		t.Run(query, func(t *testing.T) {
			b := newLiveBoard(t)
			var initial []string
			for i := range 24 {
				s := statuses[i%3]
				id := b.createIn(fmt.Sprint(i), s, dues[i%4])
				if query == "sort=position" || query == "sort=due_date" || query == "sort=created_at" ||
					query == "sort=position&status="+s || query == "sort=due_date&status="+s {
					initial = append(initial, id)
				}
			}
			count := map[string]int{}
			path := todosPath + "?limit=2&" + query
			for next, n := path, 0; next != ""; n++ {
				page := request[todoapi.TodoPage](b, "GET", next, "", http.StatusOK)
				for _, todo := range page.Items {
					count[todo.Id]++
				}
				next = ""
				if page.NextCursor != nil {
					next = path + "&cursor=" + *page.NextCursor
				}
				if n < 12 {
					b.createIn("new", statuses[n%3], dues[n%4])
				}
			}
			for id, n := range count {
				if n != 1 {
					t.Errorf("%s was read %d times", id, n)
				}
			}
			for _, id := range initial {
				if count[id] != 1 {
					t.Errorf("%s was skipped", id)
				}
			}
		})
	}
}

func TestTodoLimitBounds(t *testing.T) {
	b := newLiveBoard(t)
	b.create("a")
	b.create("b")
	for limit, status := range map[string]int{"0": 400, "-1": 400, "x": 400, "101": 400, "1": 200, "100": 200} {
		if w := b.do("GET", todosPath+"?limit="+limit, ""); w.Code != status {
			t.Errorf("limit %s: %d", limit, w.Code)
		}
	}
}
