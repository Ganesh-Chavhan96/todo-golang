//go:build e2e

package e2e_test

import (
	"strconv"

	"github.com/cucumber/godog"
)

func (w *world) trashSteps(sc *godog.ScenarioContext) {
	sc.Step(`^"([^"]*)" has (\d+) more projects in trash$`, func(name string, n int) error {
		return w.manyProjects(name, n, func(owner *user, p *project) error {
			return w.must(owner, "DELETE", "/projects/"+p.id, nil, nil)
		})
	})
	sc.Step(`^project "([^"]*)" has (\d+) todos in trash$`, w.trashedTodos)
	sc.Step(`^"([^"]*)" has deleted todo "([^"]*)"$`, func(name, title string) error {
		if err := w.onTodo(name, "DELETE", title, "", nil); err != nil {
			return err
		}
		return w.requestSucceeds()
	})
	sc.Step(`^"([^"]*)" has deleted project "([^"]*)"$`, func(name, project string) error {
		if err := w.onProject(name, "DELETE", project, "", nil); err != nil {
			return err
		}
		return w.requestSucceeds()
	})

	sc.Step(`^"([^"]*)" requests the trash of project "([^"]*)"$`, func(name, project string) error {
		return w.listOfProject(name, project, "/trash", "")
	})
	sc.Step(`^"([^"]*)" restores todo "([^"]*)"$`, func(name, title string) error {
		return w.onTrashedTodo(name, "POST", title, "/restore")
	})
	sc.Step(`^"([^"]*)" permanently deletes todo "([^"]*)"$`, func(name, title string) error {
		return w.onTrashedTodo(name, "DELETE", title, "")
	})
	sc.Step(`^"([^"]*)" requests the project trash$`, func(name string) error {
		u, err := w.session(name)
		if err != nil {
			return err
		}
		return w.list(u, "/trash/projects")
	})
	sc.Step(`^"([^"]*)" restores project "([^"]*)"$`, func(name, project string) error {
		return w.onTrashedProject(name, "POST", project, "/restore")
	})
	sc.Step(`^"([^"]*)" permanently deletes project "([^"]*)"$`, func(name, project string) error {
		return w.onTrashedProject(name, "DELETE", project, "")
	})

	sc.Step(`^the trash of project "([^"]*)" (contains|does not contain) "([^"]*)" for "([^"]*)"$`, w.trashContains)
	sc.Step(`^the trash of project "([^"]*)" is empty for "([^"]*)"$`, func(project, name string) error {
		items, err := w.trash(project, name)
		if err != nil {
			return err
		}
		return equal("trash", nil, titles(items))
	})
	sc.Step(`^the project trash of "([^"]*)" (contains|does not contain) "([^"]*)"$`, w.projectTrashContains)
}

func (w *world) trashedTodos(project string, n int) error {
	for i := range n {
		title := "Trashed " + strconv.Itoa(i)
		if err := w.seedTodo(project, map[string]any{"title": title}); err != nil {
			return err
		}
		if err := w.must(w.projects[project].owner, "DELETE", "/todos/"+w.todos[title].id, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) onTrashedTodo(name, method, title, suffix string) error {
	t, err := w.todo(title)
	if err != nil {
		return err
	}
	return w.act(name, method, "/trash/todos/"+t.id+suffix, nil)
}

func (w *world) onTrashedProject(name, method, project, suffix string) error {
	p, err := w.project(project)
	if err != nil {
		return err
	}
	return w.act(name, method, "/trash/projects/"+p.id+suffix, nil)
}

func (w *world) trash(project, name string) ([]item, error) {
	p, err := w.project(project)
	if err != nil {
		return nil, err
	}
	return w.listAll(w.users[name], "/projects/"+p.id+"/trash")
}

func (w *world) trashContains(project, verb, title, name string) error {
	items, err := w.trash(project, name)
	if err != nil {
		return err
	}
	return contains("trash", titles(items), verb, title)
}

func (w *world) projectTrashContains(name, verb, project string) error {
	items, err := w.listAll(w.users[name], "/trash/projects")
	if err != nil {
		return err
	}
	all := make([]string, len(items))
	for i, it := range items {
		all[i] = it.Name
	}
	return contains("project trash", all, verb, project)
}
