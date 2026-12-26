//go:build e2e

package e2e_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/cucumber/godog"
)

func (w *world) todoSteps(sc *godog.ScenarioContext) {
	sc.Step(`^project "([^"]*)" has a todo "([^"]*)" in "([^"]*)"$`, func(project, title, status string) error {
		return w.seedTodo(project, map[string]any{"title": title, "status": status})
	})
	sc.Step(`^project "([^"]*)" has the following todos:$`, w.seedTodos)
	sc.Step(`^project "([^"]*)" has (\d+) more todos$`, w.moreTodos)
	sc.Step(`^todo "([^"]*)" has the following subtasks:$`, w.seedSubtasks)
	sc.Step(`^"([^"]*)" has created a todo "([^"]*)" in project "([^"]*)"$`, func(name, title, project string) error {
		if err := w.createsTodo(name, title, project); err != nil {
			return err
		}
		return w.requestSucceeds()
	})
	sc.Step(`^"([^"]*)" has moved todo "([^"]*)" to "([^"]*)"$`, func(name, title, status string) error {
		if err := w.movesTo(name, title, status); err != nil {
			return err
		}
		return w.requestSucceeds()
	})
	sc.Step(`^"([^"]*)" has renamed todo "([^"]*)" to "([^"]*)"$`, func(name, from, to string) error {
		if err := w.renamesTodo(name, from, to); err != nil {
			return err
		}
		return w.requestSucceeds()
	})
	sc.Step(`^"([^"]*)" has read todo "([^"]*)"$`, w.hasRead)
	sc.Step(`^"([^"]*)" has requested the board of project "([^"]*)"$`, func(name, project string) error {
		if err := w.requestsBoard(name, project); err != nil {
			return err
		}
		return w.requestSucceeds()
	})
	sc.Step(`^"([^"]*)" has a next cursor for todos of project "([^"]*)" with "([^"]*)"$`,
		func(name, project, query string) error {
			if err := w.listOfProject(name, project, "/todos", query); err != nil {
				return err
			}
			return w.hasNextCursor()
		})

	sc.Step(`^"([^"]*)" requests the board of project "([^"]*)"$`, w.requestsBoard)
	sc.Step(`^"([^"]*)" creates a todo "([^"]*)" in project "([^"]*)"$`, w.createsTodo)
	sc.Step(`^"([^"]*)" creates a todo in project "([^"]*)" with:$`, w.createsTodoWith)
	sc.Step(`^"([^"]*)" requests todo "([^"]*)"$`, func(name, title string) error {
		return w.onTodo(name, "GET", title, "", nil)
	})
	sc.Step(`^"([^"]*)" renames todo "([^"]*)" to "([^"]*)"$`, w.renamesTodo)
	sc.Step(`^"([^"]*)" updates the todo with the version they read$`, w.updatesRead)
	sc.Step(`^"([^"]*)" and "([^"]*)" update the todo at the same time with the versions they read$`,
		w.updateTogether)
	sc.Step(`^"([^"]*)" assigns todo "([^"]*)" to "([^"]*)"$`, w.assigns)
	sc.Step(`^"([^"]*)" moves todo "([^"]*)" to "([^"]*)"$`, w.movesTo)
	sc.Step(`^"([^"]*)" moves todo "([^"]*)" (before|after) todo "([^"]*)"$`, w.movesNextTo)
	sc.Step(`^"([^"]*)" moves todos "([^"]*)" and "([^"]*)" alternately after todo "([^"]*)" (\d+) times$`,
		w.movesAlternately)
	sc.Step(`^"([^"]*)" lists todos of project "([^"]*)" with "([^"]*)"$`, func(name, project, query string) error {
		return w.listOfProject(name, project, "/todos", w.expand(query))
	})
	sc.Step(`^"([^"]*)" lists todos of project "([^"]*)" with "([^"]*)" and that cursor$`,
		func(name, project, query string) error {
			return w.listOfProject(name, project, "/todos", query+"&cursor="+w.listing.cursor)
		})
	sc.Step(`^"([^"]*)" lists todos of project "([^"]*)" with "([^"]*)" and a tampered cursor$`,
		func(name, project, query string) error {
			return w.listOfProject(name, project, "/todos", query+"&cursor="+tamper(w.listing.cursor))
		})
	sc.Step(`^"([^"]*)" reads every page of todos of project "([^"]*)" with "([^"]*)"$`, w.readsEveryPage)
	sc.Step(`^"([^"]*)" reads every page of todos of project "([^"]*)" while "([^"]*)" creates (\d+) todos$`,
		w.readsWhileCreating)
	sc.Step(`^"([^"]*)" deletes todo "([^"]*)"$`, func(name, title string) error {
		return w.onTodo(name, "DELETE", title, "", nil)
	})

	sc.Step(`^"([^"]*)" requests the subtasks of todo "([^"]*)"$`, func(name, title string) error {
		return w.listSubtasks(name, title, "")
	})
	sc.Step(`^"([^"]*)" lists subtasks of todo "([^"]*)" with "([^"]*)"$`, w.listSubtasks)
	sc.Step(`^"([^"]*)" adds the subtask "([^"]*)" to todo "([^"]*)"$`, w.addsSubtask)
	sc.Step(`^"([^"]*)" (checks off|unchecks) the subtask "([^"]*)"$`, func(name, verb, title string) error {
		return w.onSubtask(name, "PATCH", title, "", map[string]bool{"done": verb == "checks off"})
	})
	sc.Step(`^"([^"]*)" renames the subtask "([^"]*)" to "([^"]*)"$`, func(name, from, to string) error {
		err := w.onSubtask(name, "PATCH", from, "", map[string]string{"title": to})
		if err == nil && w.last.ok() {
			w.subtasks[to] = w.subtasks[from]
		}
		return err
	})
	sc.Step(`^"([^"]*)" moves the subtask "([^"]*)" (before|after) the subtask "([^"]*)"$`,
		func(name, title, position, other string) error {
			o, err := w.subtask(other)
			if err != nil {
				return err
			}
			return w.onSubtask(name, "POST", title, "/move", map[string]string{position + "_id": o.id})
		})
	sc.Step(`^"([^"]*)" deletes the subtask "([^"]*)"$`, func(name, title string) error {
		return w.onSubtask(name, "DELETE", title, "", nil)
	})

	sc.Step(`^todo "([^"]*)" has status "([^"]*)"$`, func(title, status string) error {
		return w.todoHas(title, "status", status)
	})
	sc.Step(`^todo "([^"]*)" has creator "([^"]*)"$`, func(title, name string) error {
		return w.todoHas(title, "creator_id", w.users[name].id)
	})
	sc.Step(`^the todo has:$`, w.lastTodoHas)
	sc.Step(`^the version of todo "([^"]*)" has increased$`, w.versionIncreased)
	sc.Step(`^the todo is still named "([^"]*)"$`, func(title string) error {
		return w.todoHas(title, "title", title)
	})
	sc.Step(`^the "([^"]*)" column of project "([^"]*)" is in the order "([^"]*)"$`, w.columnInOrder)
	sc.Step(`^the board of project "([^"]*)" (contains|does not contain) "([^"]*)"$`, w.boardContains)
	sc.Step(`^every todo that existed before reading is returned exactly once$`, w.seededReturnedOnce)
	sc.Step(`^the subtasks of todo "([^"]*)" are in the order "([^"]*)"$`, w.subtasksInOrder)
	sc.Step(`^todo "([^"]*)" shows progress (\d+) of (\d+)$`, w.showsProgress)
}

// expand replaces {name} with the ID of that user.
func (w *world) expand(query string) string {
	for name, u := range w.users {
		query = strings.ReplaceAll(query, "{"+name+"}", u.id)
	}
	return query
}

func tamper(cursor string) string {
	if strings.HasPrefix(cursor, "A") {
		return "B" + cursor[1:]
	}
	return "A" + cursor[1:]
}

func (w *world) keepTodo(res *response, project string) error {
	var t struct {
		ID, Title string
		Version   int
	}
	if err := res.decode(&t); err != nil {
		return err
	}
	w.todos[t.Title] = &todo{id: t.ID, title: t.Title, project: project, version: t.Version}
	return nil
}

// seedTodo creates a todo as the project's owner.
func (w *world) seedTodo(project string, body map[string]any) error {
	p, err := w.project(project)
	if err != nil {
		return err
	}
	res, err := sendPatiently("POST", api("/projects/"+p.id+"/todos"), p.owner.access, body)
	if err != nil {
		return err
	}
	if !res.ok() {
		return fmt.Errorf("setup failed: %s", res)
	}
	return w.keepTodo(res, project)
}

// fields turns table values into a request body. An empty value is left out.
func (w *world) fields(values map[string]string) (map[string]any, error) {
	body := map[string]any{}
	for field, value := range values {
		switch {
		case field == "title":
			body[field] = value
		case value == "":
		case field == "assignee":
			u, err := w.register(value)
			if err != nil {
				return nil, err
			}
			body["assignee_id"] = u.id
		default:
			body[field] = value
		}
	}
	return body, nil
}

func (w *world) seedTodos(project string, table *godog.Table) error {
	header := table.Rows[0].Cells
	for _, row := range table.Rows[1:] {
		values := map[string]string{}
		for i, cell := range row.Cells {
			values[header[i].Value] = cell.Value
		}
		body, err := w.fields(values)
		if err != nil {
			return err
		}
		if err := w.seedTodo(project, body); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) moreTodos(project string, n int) error {
	for i := range n {
		if err := w.seedTodo(project, map[string]any{"title": "Todo " + strconv.Itoa(len(w.todos)+i)}); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) createsTodo(name, title, project string) error {
	return w.createTodo(name, project, map[string]any{"title": title})
}

func (w *world) createTodo(name, project string, body map[string]any) error {
	if err := w.onProject(name, "POST", project, "/todos", body); err != nil || !w.last.ok() {
		return err
	}
	return w.keepTodo(w.last, project)
}

func (w *world) createsTodoWith(name, project string, table *godog.Table) error {
	values := map[string]string{}
	for _, row := range table.Rows {
		values[row.Cells[0].Value] = row.Cells[1].Value
	}
	body, err := w.fields(values)
	if err != nil {
		return err
	}
	return w.createTodo(name, project, body)
}

func (w *world) onTodo(name, method, title, suffix string, body any) error {
	t, err := w.todo(title)
	if err != nil {
		return err
	}
	return w.act(name, method, "/todos/"+t.id+suffix, body)
}

// view reads a todo as the owner of its project, without touching the last
// response.
func (w *world) view(title string) (map[string]any, error) {
	t, err := w.todo(title)
	if err != nil {
		return nil, err
	}
	p, err := w.project(t.project)
	if err != nil {
		return nil, err
	}
	m := map[string]any{}
	return m, w.must(p.owner, "GET", "/todos/"+t.id, nil, &m)
}

func version(m map[string]any) int {
	v, _ := m["version"].(float64)
	return int(v)
}

func (w *world) hasRead(name, title string) error {
	u, err := w.session(name)
	if err != nil {
		return err
	}
	t, err := w.todo(title)
	if err != nil {
		return err
	}
	m := map[string]any{}
	if err := w.must(u, "GET", "/todos/"+t.id, nil, &m); err != nil {
		return err
	}
	read := *t
	read.version = version(m)
	u.read, t.version = &read, read.version
	return nil
}

func (w *world) update(name, title string, change map[string]any) error {
	current, err := w.view(title)
	if err != nil {
		return err
	}
	change["version"] = version(current)
	return w.onTodo(name, "PATCH", title, "", change)
}

func (w *world) renamesTodo(name, from, to string) error {
	err := w.update(name, from, map[string]any{"title": to})
	if err == nil && w.last.ok() {
		w.todos[to] = w.todos[from]
	}
	return err
}

func (w *world) assigns(name, title, assignee string) error {
	u, err := w.register(assignee)
	if err != nil {
		return err
	}
	return w.update(name, title, map[string]any{"assignee_id": u.id})
}

func (w *world) updatesRead(name string) error {
	u := w.users[name]
	return w.call(u, "PATCH", "/todos/"+u.read.id, map[string]any{"version": u.read.version, "title": "Edit by " + name})
}

func (w *world) updateTogether(first, second string) error {
	editors := []*user{w.users[first], w.users[second]}
	var err error
	w.all, err = parallel(len(editors), func(i int) (*response, error) {
		u := editors[i]
		return send("PATCH", api("/todos/"+u.read.id), u.access,
			map[string]any{"version": u.read.version, "title": "Edit by " + u.name})
	})
	return err
}

func (w *world) movesTo(name, title, status string) error {
	return w.onTodo(name, "POST", title, "/move", map[string]string{"status": status})
}

func (w *world) movesNextTo(name, title, position, other string) error {
	o, err := w.view(other)
	if err != nil {
		return err
	}
	return w.onTodo(name, "POST", title, "/move",
		map[string]any{"status": o["status"], position + "_id": o["id"]})
}

func (w *world) movesAlternately(name, first, second, target string, times int) error {
	w.all = nil
	for i := range times {
		title := first
		if i%2 == 1 {
			title = second
		}
		if err := w.movesNextTo(name, title, "after", target); err != nil {
			return err
		}
		w.all = append(w.all, w.last)
	}
	return nil
}

func (w *world) readsEveryPage(name, project, query string) error {
	if err := w.listOfProject(name, project, "/todos", query); err != nil {
		return err
	}
	for w.requestSucceeds() == nil && w.listing.cursor != "" {
		if err := w.nextPage(name); err != nil {
			return err
		}
	}
	return w.requestSucceeds()
}

// readsWhileCreating reads in pages of 10, and creates the todos between the
// pages and at the same time as them.
func (w *world) readsWhileCreating(name, project, creator string, n int) error {
	p, err := w.project(project)
	if err != nil {
		return err
	}
	c, err := w.session(creator)
	if err != nil {
		return err
	}
	if err := w.listOfProject(name, project, "/todos", "sort=created_at&limit=10"); err != nil {
		return err
	}
	var wg sync.WaitGroup
	errs := make(chan error, n)
	wg.Go(func() {
		for i := range n {
			errs <- w.must(c, "POST", "/projects/"+p.id+"/todos",
				map[string]any{"title": "Late " + strconv.Itoa(i)}, nil)
		}
	})
	for w.requestSucceeds() == nil && w.listing.cursor != "" && err == nil {
		err = w.nextPage(name)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			return e
		}
	}
	if err != nil {
		return err
	}
	return w.requestSucceeds()
}

func (w *world) seededReturnedOnce() error {
	for title, t := range w.todos {
		n := 0
		for _, id := range w.listing.ids {
			if id == t.id {
				n++
			}
		}
		if n != 1 {
			return fmt.Errorf("todo %q was returned %d times", title, n)
		}
	}
	return w.noRepeats()
}

func (w *world) requestsBoard(name, project string) error {
	return w.listOfProject(name, project, "/todos", "sort=position&limit=100")
}

func (w *world) todoHas(title, field string, want any) error {
	got, err := w.view(title)
	if err != nil {
		return err
	}
	if got[field] != want {
		return fmt.Errorf("todo %q: %s is %v, want %v", title, field, got[field], want)
	}
	return nil
}

func (w *world) lastTodoHas(table *godog.Table) error {
	got, err := w.lastItem()
	if err != nil {
		return err
	}
	for _, row := range table.Rows {
		field, value := row.Cells[0].Value, row.Cells[1].Value
		var want any = value
		switch {
		case field == "assignee" && value != "":
			field, want = "assignee_id", w.users[value].id
		case field == "assignee":
			field, want = "assignee_id", nil
		}
		actual, present := got[field]
		if !present || actual != want {
			return fmt.Errorf("%s: want %v: %s", field, want, w.last)
		}
	}
	return nil
}

func (w *world) versionIncreased(title string) error {
	got, err := w.view(title)
	if err != nil {
		return err
	}
	if before := w.todos[title].version; version(got) <= before {
		return fmt.Errorf("version of %q is %d, was %d", title, version(got), before)
	}
	return nil
}

// board returns the todos of a project in board order, as its owner sees them.
func (w *world) board(project, query string) ([]item, error) {
	p, err := w.project(project)
	if err != nil {
		return nil, err
	}
	return w.listAll(p.owner, withQuery("/projects/"+p.id+"/todos?sort=position", query))
}

func titles(items []item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Title
	}
	return out
}

func (w *world) columnInOrder(status, project, csv string) error {
	items, err := w.board(project, "status="+status)
	if err != nil {
		return err
	}
	return equal(status+" column", names(csv), titles(items))
}

func (w *world) boardContains(project, verb, title string) error {
	items, err := w.board(project, "")
	if err != nil {
		return err
	}
	return contains("board", titles(items), verb, title)
}

func contains(what string, all []string, verb, one string) error {
	if slices.Contains(all, one) != (verb == "contains") {
		return fmt.Errorf("%s %v: want that it %s %q", what, all, verb, one)
	}
	return nil
}

func (w *world) listSubtasks(name, title, query string) error {
	t, err := w.todo(title)
	if err != nil {
		return err
	}
	u, err := w.session(name)
	if err != nil {
		return err
	}
	return w.list(u, withQuery("/todos/"+t.id+"/subtasks", query))
}

func (w *world) keepSubtask(body []byte, todo string) error {
	var s struct{ ID, Title string }
	if err := json.Unmarshal(body, &s); err != nil {
		return fmt.Errorf("decode subtask: %w", err)
	}
	w.subtasks[s.Title] = subtask{id: s.ID, todo: todo}
	return nil
}

func (w *world) addsSubtask(name, title, todo string) error {
	err := w.onTodo(name, "POST", todo, "/subtasks", map[string]string{"title": title})
	if err != nil || !w.last.ok() {
		return err
	}
	return w.keepSubtask(w.last.body, todo)
}

func (w *world) seedSubtasks(todo string, table *godog.Table) error {
	t, err := w.todo(todo)
	if err != nil {
		return err
	}
	owner := w.projects[t.project].owner
	for _, row := range table.Rows[1:] {
		var created json.RawMessage
		err := w.must(owner, "POST", "/todos/"+t.id+"/subtasks",
			map[string]string{"title": row.Cells[0].Value}, &created)
		if err != nil {
			return err
		}
		if err := w.keepSubtask(created, todo); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) onSubtask(name, method, title, suffix string, body any) error {
	s, err := w.subtask(title)
	if err != nil {
		return err
	}
	return w.act(name, method, "/subtasks/"+s.id+suffix, body)
}

func (w *world) subtasksInOrder(todo, csv string) error {
	t, err := w.todo(todo)
	if err != nil {
		return err
	}
	items, err := w.listAll(w.projects[t.project].owner, "/todos/"+t.id+"/subtasks")
	if err != nil {
		return err
	}
	return equal("subtasks", names(csv), titles(items))
}

func (w *world) showsProgress(title string, done, total int) error {
	got, err := w.view(title)
	if err != nil {
		return err
	}
	progress, _ := got["subtask_progress"].(map[string]any)
	if progress["done"] != float64(done) || progress["total"] != float64(total) {
		return fmt.Errorf("progress is %v, want %d of %d", progress, done, total)
	}
	return nil
}
