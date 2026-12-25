package store_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/events"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/model"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/todo/store/migrations"
)

// boardFixture has the project "p" of "owner" with the collaborator "col".
func boardFixture(t *testing.T) fixture {
	t.Helper()
	f := newFixture(t)
	f.project("p", "owner")
	f.member("p", "col", at(0))
	return f
}

func newTodo(id string, status model.TodoStatus, when time.Time) model.Todo {
	return model.Todo{
		ID: id, ProjectID: "p", Title: "Title " + id, Status: status, Priority: model.PriorityMedium,
		CreatorID: "owner", CreatedAt: when, UpdatedAt: when,
	}
}

func (f fixture) create(t model.Todo) model.Todo {
	f.t.Helper()
	created, err := f.s.CreateTodo(f.t.Context(), t)
	if err != nil {
		f.t.Fatal(err)
	}
	return created
}

func todoIDs(todos []model.Todo) []string {
	ids := make([]string, len(todos))
	for i, t := range todos {
		ids[i] = t.ID
	}
	return ids
}

func (f fixture) column(status model.TodoStatus) []string {
	f.t.Helper()
	todos, err := f.s.ListTodos(f.t.Context(), "p",
		model.TodoFilter{Status: &status, Sort: model.TodoSortPosition}, at(0), nil, 100)
	if err != nil {
		f.t.Fatal(err)
	}
	return todoIDs(todos)
}

func TestCreateTodo(t *testing.T) {
	f := boardFixture(t)
	due, col := at(time.Hour), "col"
	in := newTodo("a", model.TodoPending, at(time.Second))
	in.Description, in.Priority, in.DueDate, in.AssigneeID = "About", model.PriorityHigh, &due, &col
	seen := f.eventCount()

	got := f.create(in)
	want := in
	want.Position, want.Version = 1024, 1
	if !equalTodos(got, want) {
		t.Errorf("created\n got %+v\nwant %+v", got, want)
	}
	read, err := f.s.Todo(t.Context(), "a", "col")
	if err != nil || !equalTodos(read, want) {
		t.Errorf("read %+v, %v", read, err)
	}
	f.wantEvents(seen,
		ev(events.TodoCreated, "p", "owner", at(time.Second), map[string]any{
			"todo_id": "a", "title": "Title a", "status": "pending", "priority": "high",
			"due_date": "2026-03-01T07:30:00.123456Z",
		}),
		ev(events.TodoAssigned, "p", "owner", at(time.Second), map[string]any{
			"todo_id": "a", "title": "Title a", "assignee_id": "col", "previous_assignee_id": nil,
		}))

	// Each column has its own end.
	if b := f.create(newTodo("b", model.TodoPending, at(0))); b.Position != 2048 {
		t.Errorf("position %d, want 2048", b.Position)
	}
	if c := f.create(newTodo("c", model.TodoDone, at(0))); c.Position != 1024 {
		t.Errorf("position %d, want 1024", c.Position)
	}

	stranger := "stranger"
	bad := newTodo("x", model.TodoPending, at(0))
	bad.AssigneeID = &stranger
	f.wantErr(model.ReferenceError{Field: model.FieldAssigneeID}, func() error {
		_, err := f.s.CreateTodo(t.Context(), bad)
		return err
	})
	// The project check comes before the assignee check.
	bad.CreatorID = stranger
	f.wantErr(model.ErrNotFound, func() error {
		_, err := f.s.CreateTodo(t.Context(), bad)
		return err
	})
}

func equalTodos(a, b model.Todo) bool {
	sameTime := func(x, y *time.Time) bool {
		return x == nil && y == nil || x != nil && y != nil && x.Equal(*y)
	}
	sameID := func(x, y *string) bool { return x == nil && y == nil || x != nil && y != nil && *x == *y }
	if !sameTime(a.DueDate, b.DueDate) || !sameID(a.AssigneeID, b.AssigneeID) ||
		!a.CreatedAt.Equal(b.CreatedAt) || !a.UpdatedAt.Equal(b.UpdatedAt) {
		return false
	}
	a.DueDate, b.DueDate, a.AssigneeID, b.AssigneeID = nil, nil, nil, nil
	a.CreatedAt, b.CreatedAt, a.UpdatedAt, b.UpdatedAt = time.Time{}, time.Time{}, time.Time{}, time.Time{}
	return a == b
}

func TestUpdateTodo(t *testing.T) {
	f := boardFixture(t)
	ctx := t.Context()
	due, col, owner, stranger := at(time.Hour), "col", "owner", "stranger"
	in := newTodo("a", model.TodoPending, at(0))
	in.DueDate, in.AssigneeID = &due, &col
	f.create(in)
	seen := f.eventCount()

	// Omitted fields keep their value.
	title := "New"
	got, err := f.s.UpdateTodo(ctx, "a", "col", model.TodoPatch{Version: 1, Title: &title}, at(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "New" || got.Version != 2 || got.DueDate == nil || got.AssigneeID == nil ||
		!got.UpdatedAt.Equal(at(time.Minute)) || got.Priority != model.PriorityMedium {
		t.Errorf("todo %+v", got)
	}
	f.wantEvents(seen, ev(events.TodoUpdated, "p", "col", at(time.Minute), map[string]any{
		"todo_id": "a", "title": "New", "priority": "medium", "due_date": "2026-03-01T07:30:00.123456Z",
	}))

	// Null clears.
	seen = f.eventCount()
	description, low := "D", model.PriorityLow
	got, err = f.s.UpdateTodo(ctx, "a", "owner", model.TodoPatch{
		Version: 2, Description: &description, Priority: &low,
		DueDate:    model.Nullable[time.Time]{Set: true, Null: true},
		AssigneeID: model.Nullable[string]{Set: true, Null: true},
	}, at(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if got.DueDate != nil || got.AssigneeID != nil || got.Version != 3 || got.Description != "D" || got.Priority != low {
		t.Errorf("todo %+v", got)
	}
	f.wantEvents(seen,
		ev(events.TodoUpdated, "p", "owner", at(2*time.Minute), map[string]any{
			"todo_id": "a", "title": "New", "priority": "low", "due_date": nil,
		}),
		ev(events.TodoAssigned, "p", "owner", at(2*time.Minute), map[string]any{
			"todo_id": "a", "title": "New", "assignee_id": nil, "previous_assignee_id": "col",
		}))

	// The same assignee again is no assignment.
	for i, want := range []int{2, 1} {
		seen = f.eventCount()
		patch := model.TodoPatch{Version: int64(3 + i), AssigneeID: model.Nullable[string]{Set: true, Value: owner}}
		if _, err = f.s.UpdateTodo(ctx, "a", "owner", patch, at(0)); err != nil {
			t.Fatal(err)
		}
		if n := f.eventCount() - seen; n != want {
			t.Errorf("update %d: %d events, want %d", i, n, want)
		}
	}

	update := func(todoID, actor string, patch model.TodoPatch) func() error {
		return func() error {
			_, err := f.s.UpdateTodo(ctx, todoID, actor, patch, at(0))
			return err
		}
	}
	unknown := model.Nullable[string]{Set: true, Value: stranger}
	// Visibility, then version, then assignee.
	f.wantErr(model.ErrNotFound, update("a", stranger, model.TodoPatch{Version: 1, AssigneeID: unknown}))
	f.wantErr(model.ErrNotFound, update("none", "owner", model.TodoPatch{Version: 1}))
	f.wantErr(conflict(model.ReasonStaleVersion), update("a", "owner", model.TodoPatch{Version: 1, AssigneeID: unknown}))
	f.wantErr(model.ReferenceError{Field: model.FieldAssigneeID},
		update("a", "owner", model.TodoPatch{Version: 5, AssigneeID: unknown}))
}

func TestMoveTodo(t *testing.T) {
	f := boardFixture(t)
	ctx := t.Context()
	for _, id := range []string{"a", "b", "c"} {
		f.create(newTodo(id, model.TodoPending, at(0)))
	}
	f.create(newTodo("d", model.TodoDone, at(0)))
	move := func(id string, status model.TodoStatus, before, after string) (model.Todo, error) {
		m := model.TodoMove{Status: status}
		if before != "" {
			m.BeforeID = &before
		}
		if after != "" {
			m.AfterID = &after
		}
		return f.s.MoveTodo(ctx, id, "col", m, at(time.Minute))
	}
	seen := f.eventCount()

	got, err := move("c", model.TodoPending, "a", "")
	if err != nil || got.Version != 2 || !got.UpdatedAt.Equal(at(time.Minute)) {
		t.Fatalf("move: %+v, %v", got, err)
	}
	if want := []string{"c", "a", "b"}; !slices.Equal(f.column(model.TodoPending), want) {
		t.Errorf("column %v, want %v", f.column(model.TodoPending), want)
	}
	f.wantEvents(seen, ev(events.TodoMoved, "p", "col", at(time.Minute), map[string]any{
		"todo_id": "c", "title": "Title c", "status": "pending", "previous_status": "pending",
	}))

	if got, err = move("a", model.TodoDone, "", "d"); err != nil || got.Status != model.TodoDone {
		t.Fatalf("move: %+v, %v", got, err)
	}
	if _, err = move("b", model.TodoDone, "", ""); err != nil {
		t.Fatal(err)
	}
	if want := []string{"d", "a", "b"}; !slices.Equal(f.column(model.TodoDone), want) {
		t.Errorf("column %v, want %v", f.column(model.TodoDone), want)
	}

	// No gap: the column is renumbered, and the others keep version and time.
	f.exec("UPDATE todos SET position = CASE id WHEN 'd' THEN 1 WHEN 'a' THEN 2 ELSE 3 END WHERE status = 'done'")
	others := func() string {
		return f.str(`SELECT group_concat(id || version || updated_at) FROM
			(SELECT id, version, updated_at FROM todos WHERE id IN ('d', 'a', 'b') ORDER BY id)`)
	}
	before := others()
	if _, err = move("c", model.TodoDone, "a", ""); err != nil {
		t.Fatal(err)
	}
	if want := []string{"d", "c", "a", "b"}; !slices.Equal(f.column(model.TodoDone), want) {
		t.Errorf("column %v, want %v", f.column(model.TodoDone), want)
	}
	if after := others(); after != before {
		t.Errorf("renumbering changed %s to %s", before, after)
	}

	// A trashed todo is no target, and another column or the todo itself isn't
	// either.
	if err := f.s.TrashTodo(ctx, "b", "col", at(0)); err != nil {
		t.Fatal(err)
	}
	f.create(newTodo("e", model.TodoPending, at(0)))
	for _, tt := range []struct{ before, after, field string }{
		{before: "b", field: model.FieldBeforeID},
		{after: "e", field: model.FieldAfterID},
		{before: "c", field: model.FieldBeforeID},
		{after: "none", field: model.FieldAfterID},
	} {
		f.wantErr(model.ReferenceError{Field: tt.field}, func() error {
			_, err := move("c", model.TodoDone, tt.before, tt.after)
			return err
		})
	}
	f.wantErr(model.ErrNotFound, func() error {
		_, err := move("b", model.TodoDone, "none", "")
		return err
	})
}

func TestTrashTodo(t *testing.T) {
	f := boardFixture(t)
	ctx := t.Context()
	f.create(newTodo("a", model.TodoPending, at(0)))
	f.create(newTodo("b", model.TodoPending, at(0)))
	seen := f.eventCount()

	if err := f.s.TrashTodo(ctx, "b", "col", at(time.Minute)); err != nil {
		t.Fatal(err)
	}
	row := f.str(`SELECT deleted_by || ' ' || (deleted_at = updated_at) || ' ' || version || ' ' || trashed_with_project
		FROM todos WHERE id = 'b'`)
	if row != "col 1 1 0" {
		t.Errorf("row %q", row)
	}
	f.wantEvents(seen, ev(events.TodoTrashed, "p", "col", at(time.Minute), map[string]any{
		"todo_id": "b", "title": "Title b",
	}))
	f.wantErr(model.ErrNotFound, func() error { return f.s.TrashTodo(ctx, "b", "col", at(0)) })
	f.wantErr(model.ErrNotFound, func() error { return f.s.TrashTodo(ctx, "a", "stranger", at(0)) })
	f.wantErr(model.ErrNotFound, func() error {
		_, err := f.s.Todo(ctx, "b", "owner")
		return err
	})
	if got := f.column(model.TodoPending); !slices.Equal(got, []string{"a"}) {
		t.Errorf("column %v", got)
	}
	// The trash isn't part of the column maximum.
	if c := f.create(newTodo("c", model.TodoPending, at(0))); c.Position != 2048 {
		t.Errorf("position %d, want 2048", c.Position)
	}
}

// listFixture has todos of every status, with equal positions across columns,
// equal times and due dates, and todos without a due date.
func listFixture(t *testing.T) fixture {
	t.Helper()
	f := boardFixture(t)
	col := "col"
	for i, tt := range []struct {
		id, title string
		status    model.TodoStatus
		due       time.Duration // 0 is none
		created   time.Duration
	}{
		{"a", "Learn Go", model.TodoDone, -time.Hour, 3},
		{"b", "100% done_now", model.TodoPending, -time.Hour, 1},
		{"c", "back\\slash", model.TodoInProgress, time.Hour, 1},
		{"d", "learn SQL", model.TodoPending, 0, 2},
		{"e", "other", model.TodoInProgress, 0, 0},
		{"f", "other", model.TodoPending, time.Hour, 4},
		{"g", "gone", model.TodoPending, 0, 0},
	} {
		in := newTodo(tt.id, tt.status, at(tt.created*time.Second))
		in.Title = tt.title
		if tt.due != 0 {
			due := at(tt.due)
			in.DueDate = &due
		}
		if i%2 == 0 {
			in.AssigneeID, in.Priority = &col, model.PriorityHigh
		}
		f.create(in)
	}
	if err := f.s.TrashTodo(t.Context(), "g", "owner", at(0)); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestListTodos(t *testing.T) {
	f := listFixture(t)
	pending, col, stranger, high, yes, no := model.TodoPending, "col", "stranger", model.PriorityHigh, true, false
	for _, tt := range []struct {
		name   string
		filter model.TodoFilter
		want   string
	}{
		{"board order", model.TodoFilter{Sort: model.TodoSortPosition}, "bdfceag"},
		{"column", model.TodoFilter{Sort: model.TodoSortPosition, Status: &pending}, "bdf"},
		{"due date", model.TodoFilter{Sort: model.TodoSortDueDate}, "abcfde"},
		{"created", model.TodoFilter{Sort: model.TodoSortCreatedAt}, "ebcdaf"},
		{"assignee", model.TodoFilter{AssigneeID: &col}, "ce" + "a"},
		{"not a member", model.TodoFilter{AssigneeID: &stranger}, ""},
		{"priority", model.TodoFilter{Priority: &high}, "cea"},
		{"overdue", model.TodoFilter{Overdue: &yes}, "b"},
		{"not overdue", model.TodoFilter{Overdue: &no}, "dfcea"},
		{"search ignores case", model.TodoFilter{Query: "LEARN"}, "da"},
		{"percent", model.TodoFilter{Query: "%"}, "b"},
		{"underscore", model.TodoFilter{Query: "_"}, "b"},
		{"backslash", model.TodoFilter{Query: `\`}, "c"},
		{"all at once", model.TodoFilter{Status: &pending, Query: "o", Overdue: &no}, "f"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Every page size reads the same list, so each row can be a cursor.
			for _, limit := range []int{1, 2, 100} {
				var (
					after *model.TodoKey
					got   strings.Builder
				)
				for {
					rows, err := f.s.ListTodos(t.Context(), "p", tt.filter, at(0), after, limit)
					if err != nil {
						t.Fatal(err)
					}
					more := len(rows) > limit
					if more {
						rows = rows[:limit]
					}
					for _, r := range rows {
						got.WriteString(r.ID)
					}
					if !more {
						break
					}
					last := rows[len(rows)-1]
					after = &model.TodoKey{
						Status: last.Status, Position: last.Position, DueDate: last.DueDate,
						CreatedAt: last.CreatedAt, ID: last.ID,
					}
				}
				want := strings.ReplaceAll(tt.want, "g", "") // trashed
				if got.String() != want {
					t.Errorf("limit %d: %q, want %q", limit, got.String(), want)
				}
			}
		})
	}
}

func TestListTodosQueriesSeekIndexes(t *testing.T) {
	f := newFixture(t)
	due, pending := at(0), model.TodoPending
	key := &model.TodoKey{Status: pending, Position: 1, DueDate: &due, CreatedAt: at(0), ID: "i"}
	for _, tt := range []struct {
		name  string
		sort  model.TodoSort
		col   *model.TodoStatus
		after *model.TodoKey
		want  string // in the plan
	}{
		{name: "board first", sort: model.TodoSortPosition, want: "idx_todos_status_position (project_id=?)"},
		{
			name: "board next", sort: model.TodoSortPosition, after: key,
			want: "idx_todos_status_position (project_id=? AND (status_rank,position,id)>(?,?,?))",
		},
		{name: "column first", sort: model.TodoSortPosition, col: &pending, want: "idx_todos_board"},
		{name: "column next", sort: model.TodoSortPosition, col: &pending, after: key, want: "(position,id)>(?,?)"},
		{name: "due first", sort: model.TodoSortDueDate, want: "idx_todos_due"},
		{name: "due next", sort: model.TodoSortDueDate, after: key, want: "idx_todos_due (project_id=? AND <expr>>?)"},
		{
			name: "due next without date", sort: model.TodoSortDueDate, after: &model.TodoKey{ID: "i"},
			want: "idx_todos_due (project_id=? AND <expr>>?)",
		},
		{name: "created first", sort: model.TodoSortCreatedAt, want: "idx_todos_created"},
		{name: "created next", sort: model.TodoSortCreatedAt, after: key, want: "(created_at,id)>(?,?)"},
	} {
		query, args := store.ListTodosQuery("p", model.TodoFilter{Sort: tt.sort, Status: tt.col}, at(0), tt.after, 2)
		rows, err := f.db.Read.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+query, args...)
		if err != nil {
			t.Fatal(err)
		}
		plan := ""
		for rows.Next() {
			var (
				id, parent, unused int
				detail             string
			)
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				t.Fatal(err)
			}
			plan += "\n" + detail
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(plan, tt.want) || strings.Contains(plan, "TEMP B-TREE") {
			t.Errorf("%s: %s", tt.name, plan)
		}
	}
}

func TestStatusRankMigrationDownAndUp(t *testing.T) {
	f := boardFixture(t)
	f.create(newTodo("a", model.TodoDone, at(0)))
	provider, err := goose.NewProvider(goose.DialectSQLite3, f.db.Write, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	const indexes = `SELECT group_concat(name) FROM
		(SELECT name FROM sqlite_schema WHERE name IN ('idx_todos_position', 'idx_todos_status_position') ORDER BY name)`
	if got := f.str(indexes); got != "idx_todos_position" {
		t.Errorf("after down: %s", got)
	}
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := f.str(indexes); got != "idx_todos_status_position" {
		t.Errorf("after up: %s", got)
	}
	if got := f.str("SELECT status_rank FROM todos WHERE id = 'a'"); got != "2" {
		t.Errorf("status_rank = %s", got)
	}
}
