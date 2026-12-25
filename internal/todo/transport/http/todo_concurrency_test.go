package httptransport

// The concurrency tests of the board (AC-17.3, AC-19.7): requests of the real
// service and store on a SQLite file, sent from several goroutines.

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	todoapi "github.com/Ganesh-Chavhan96/todo-golang/internal/gen/openapi/todo"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/config"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/cursor"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/sqlitex"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/service"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store/migrations"
)

type liveBoard struct {
	todoHandler
	t  *testing.T
	db *sqlitex.DB
}

// newLiveBoard has the project projectID of userID.
func newLiveBoard(t *testing.T) liveBoard {
	t.Helper()
	db, err := sqlitex.Open(t.Context(), filepath.Join(t.TempDir(), "todo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := sqlitex.Migrate(t.Context(), db.Write, migrations.FS); err != nil {
		t.Fatal(err)
	}
	s := store.New(db)
	if err := s.CreateProject(t.Context(), model.Project{
		ID: projectID, OwnerID: userID, Name: "Board", CreatedAt: testTime, UpdatedAt: testTime,
	}); err != nil {
		t.Fatal(err)
	}
	codec, err := cursor.New([]config.CursorKey{{Version: "v1", Key: []byte("0123456789abcdef0123456789abcdef")}})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := service.NewTodoService(service.TodoDeps{Store: s, Projects: s, Cursor: codec})
	if err != nil {
		t.Fatal(err)
	}
	return liveBoard{todoHandler: newTodoHandler(t, svc), t: t, db: db}
}

// request sends a request and decodes the body of its response. It can be
// called from any goroutine.
func request[T any](b liveBoard, method, path, body string, status int) T {
	var out T
	w := b.do(method, path, body)
	if w.Code != status {
		b.t.Errorf("%s %s %s: status %d: %s", method, path, body, w.Code, w.Body)
		return out
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		b.t.Error(err)
	}
	return out
}

func (b liveBoard) create(title string) todoapi.Todo {
	return request[todoapi.Todo](b, "POST", todosPath,
		fmt.Sprintf(`{"title":%q,"due_date":"2027-01-15T17:00:00Z"}`, title), http.StatusCreated)
}

// readAll reads every page of the list.
func (b liveBoard) readAll(query string, limit int) []todoapi.Todo {
	var all []todoapi.Todo
	path := fmt.Sprintf("%s?limit=%d&%s", todosPath, limit, query)
	for next := path; ; {
		page := request[todoapi.TodoPage](b, "GET", next, "", http.StatusOK)
		all = append(all, page.Items...)
		if page.NextCursor == nil {
			return all
		}
		next = path + "&cursor=" + *page.NextCursor
	}
}

// together runs f n times at once.
func together(n int, f func(i int)) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			f(i)
		})
	}
	close(start)
	wg.Wait()
}

func TestConcurrentEditsOfOneVersion(t *testing.T) {
	b := newLiveBoard(t)
	id := b.create("a").Id
	for version := 1; version <= 10; version++ {
		var codes [4]int
		together(len(codes), func(i int) {
			codes[i] = b.do("PATCH", "/api/v1/todos/"+id,
				fmt.Sprintf(`{"version":%d,"title":"edit %d"}`, version, i)).Code
		})
		slices.Sort(codes[:])
		if codes != [4]int{200, 409, 409, 409} {
			t.Fatalf("version %d: %v", version, codes)
		}
	}
	got := request[todoapi.Todo](b, "GET", "/api/v1/todos/"+id, "", http.StatusOK)
	var events int
	if err := b.db.Read.QueryRowContext(t.Context(),
		"SELECT COUNT(*) FROM outbox WHERE type = 'TodoUpdated'").Scan(&events); err != nil {
		t.Fatal(err)
	}
	if got.Version != 11 || events != 10 {
		t.Errorf("version %d with %d events", got.Version, events)
	}
}

func TestConcurrentMovesInOneColumn(t *testing.T) {
	const todos, movers, moves = 8, 6, 15
	b := newLiveBoard(t)
	ids := make([]string, todos)
	for i := range ids {
		ids[i] = b.create(fmt.Sprint(i)).Id
		// Leave no gaps, so that the moves also renumber the column.
		if _, err := b.db.Write.ExecContext(t.Context(),
			"UPDATE todos SET position = ? WHERE id = ?", i+1, ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	together(movers, func(m int) {
		r := rand.New(rand.NewPCG(1, uint64(m))) //nolint:gosec // a repeatable test
		for range moves {
			i := r.IntN(todos)
			other := ids[(i+1+r.IntN(todos-1))%todos]
			side := []string{"before_id", "after_id"}[r.IntN(2)]
			request[todoapi.Todo](b, "POST", "/api/v1/todos/"+ids[i]+"/move",
				fmt.Sprintf(`{"status":"pending",%q:%q}`, side, other), http.StatusOK)
		}
	})

	got := b.readAll("status=pending", 3)
	seen := map[string]bool{}
	var versions int64
	for i, todo := range got {
		seen[todo.Id] = true
		versions += todo.Version - 1
		if i > 0 && todo.Position <= got[i-1].Position {
			t.Errorf("position %d follows %d", todo.Position, got[i-1].Position)
		}
	}
	if len(got) != todos || len(seen) != todos {
		t.Errorf("%d todos, %d distinct, want %d", len(got), len(seen), todos)
	}
	if versions != movers*moves {
		t.Errorf("versions rose by %d, want %d", versions, movers*moves)
	}
}

func TestPagingWhileTodosAreAdded(t *testing.T) {
	for _, sort := range []model.TodoSort{model.TodoSortPosition, model.TodoSortDueDate, model.TodoSortCreatedAt} {
		t.Run(string(sort), func(t *testing.T) {
			b := newLiveBoard(t)
			var initial []string
			for i := range 20 {
				initial = append(initial, b.create(fmt.Sprint(i)).Id)
			}
			done := make(chan struct{})
			var wg sync.WaitGroup
			wg.Go(func() {
				defer close(done)
				for i := range 40 {
					b.create(fmt.Sprint("new ", i))
				}
			})
			// Read the list again and again while it grows.
			for adding := true; adding; {
				select {
				case <-done:
					adding = false
				default:
				}
				count := map[string]int{}
				for _, todo := range b.readAll("sort="+string(sort), 3) {
					count[todo.Id]++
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
				if t.Failed() {
					break
				}
			}
			wg.Wait()
		})
	}
}

func TestTamperedTodoCursor(t *testing.T) {
	b := newLiveBoard(t)
	b.create("a")
	b.create("b")
	page := request[todoapi.TodoPage](b, "GET", todosPath+"?limit=1", "", http.StatusOK)
	if page.NextCursor == nil {
		t.Fatal("no next page")
	}
	for _, query := range []string{"cursor=x" + *page.NextCursor, "status=pending&cursor=" + *page.NextCursor} {
		got := request[todoapi.Error](b, "GET", todosPath+"?"+query, "", http.StatusBadRequest)
		if got.Error.Code != "invalid_cursor" {
			t.Errorf("%s: code %q", query, got.Error.Code)
		}
	}
}
