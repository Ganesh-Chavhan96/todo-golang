//go:build e2e

package e2e_test

import (
	"fmt"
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
	sc.Step(`^the request returns status (\d+)$`, func(status int) error {
		if w.last == nil || w.last.status != status {
			return fmt.Errorf("want status %d: %v", status, w.last)
		}
		return nil
	})
	sc.Step(`^the newest event "([^"]*)" sees in project "([^"]*)" becomes "([^"]*)" with "([^"]*)" "([^"]*)"$`,
		w.newestEventBecomes)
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
	return poll(func() (bool, any, error) {
		events, err := w.listAll(as, path)
		return err == nil && done(events), events, err
	})
}

// poll repeats check until it is done. seen is what the last check read.
func poll(check func() (done bool, seen any, err error)) error {
	deadline := time.Now().Add(time.Minute)
	for {
		done, seen, err := check()
		if err != nil || done {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the feed did not catch up: %v", seen)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// newestEventBecomes waits for the first event of the feed, which is ordered
// newest first, to have this type and data. The type alone is not enough: while
// the feed is behind, its newest event can be an earlier one of the same type.
// A value that names a user stands for the ID of that user.
func (w *world) newestEventBecomes(name, project, kind, field, value string) error {
	p, err := w.project(project)
	if err != nil {
		return err
	}
	if u := w.users[value]; u != nil {
		value = u.id
	}
	return poll(func() (bool, any, error) {
		var feed struct {
			Items []struct {
				Type string
				Data map[string]any
			}
		}
		err := w.must(w.users[name], "GET", "/projects/"+p.id+"/activity", nil, &feed)
		done := len(feed.Items) > 0 && feed.Items[0].Type == kind && feed.Items[0].Data[field] == value
		seen := fmt.Sprintf("want newest event %s with %s %q, newest seen %v", kind, field, value, feed.Items[:min(1, len(feed.Items))])
		return done, seen, err
	})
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
