//go:build e2e

package e2e_test

import (
	"fmt"
	"slices"
	"time"

	"github.com/cucumber/godog"
)

// Events reach the feed through a queue, so these steps poll. Under the load of
// the whole suite the feed has been more than 20 s behind.
func (w *world) activitySteps(sc *godog.ScenarioContext) {
	sc.Step(`^"([^"]*)" requests the activity feed of project "([^"]*)"$`, func(name, project string) error {
		return w.listOfProject(name, project, "/activity", "")
	})
	sc.Step(`^the feed eventually lists these events newest first:$`, w.feedLists)
	sc.Step(`^the activity feed of project "([^"]*)" eventually shows "([^"]*)" a "([^"]*)" event$`,
		func(project, name, kind string) error {
			p, err := w.project(project)
			if err != nil {
				return err
			}
			return w.eventually(w.users[name], "/projects/"+p.id+"/activity", func(events []item) bool {
				return slices.ContainsFunc(events, func(e item) bool { return e.Type == kind })
			})
		})
	sc.Step(`^the activity feed of project "([^"]*)" has caught up$`, func(project string) error {
		p, err := w.project(project)
		if err != nil {
			return err
		}
		return w.eventually(p.owner, "/projects/"+p.id+"/activity", func(events []item) bool {
			created := 0
			for _, e := range events {
				if e.Type == "TodoCreated" {
					created++
				}
			}
			return created >= len(w.todos)
		})
	})
}

func (w *world) eventually(as *user, path string, done func([]item) bool) error {
	deadline := time.Now().Add(time.Minute)
	for {
		events, err := w.listAll(as, path)
		if err != nil {
			return err
		}
		if done(events) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the feed did not catch up: %v", events)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// feedLists expects the listed events in this order. The feed may have others
// between them.
func (w *world) feedLists(table *godog.Table) error {
	want := table.Rows[1:]
	return w.eventually(w.listing.as, w.listing.path, func(events []item) bool {
		next := 0
		for _, e := range events {
			if next < len(want) && e.Type == want[next].Cells[0].Value &&
				e.ActorID == w.users[want[next].Cells[1].Value].id {
				next++
			}
		}
		return next == len(want)
	})
}
