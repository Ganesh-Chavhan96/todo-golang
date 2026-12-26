//go:build e2e

package e2e_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/cucumber/godog"
)

// platformSteps are for the rate limits, the operations endpoints and the
// concurrency scenarios.
func (w *world) platformSteps(sc *godog.ScenarioContext) {
	sc.Step(`^a visitor sends (\d+) logins for identifier "([^"]*)" within one minute$`,
		func(n int, identifier string) error {
			return w.sendsLogins(n, func(int) string { return w.unique(identifier) })
		})
	sc.Step(`^"([^"]*)" sends (\d+) project list requests at once$`, w.burst)
	sc.Step(`^the first (\d+) responses are not rate limited$`, func(n int) error {
		for _, r := range w.all[:n] {
			if r.status == http.StatusTooManyRequests {
				return fmt.Errorf("rate limited too early: %s", r)
			}
		}
		return nil
	})
	sc.Step(`^at least (\d+) responses succeed$`, func(n int) error {
		if got, _ := w.matching((*response).ok); got < n {
			return fmt.Errorf("want at least %d successes, got %d", n, got)
		}
		return nil
	})
	sc.Step(`^the response has a "([^"]*)" header$`, func(name string) error { return hasHeader(w.last, name) })
	sc.Step(`^every rate-limited response has a "([^"]*)" header$`, func(name string) error {
		for _, r := range w.all {
			if r.status != http.StatusTooManyRequests {
				continue
			}
			if err := hasHeader(r, name); err != nil {
				return err
			}
		}
		return nil
	})
	sc.Step(`^the response has "RateLimit-\*" headers$`, func() error {
		for _, name := range []string{"RateLimit-Limit", "RateLimit-Remaining", "RateLimit-Reset"} {
			if err := hasHeader(w.last, name); err != nil {
				return err
			}
		}
		return nil
	})

	sc.Step(`^a visitor requests "([^"]*)" of the (auth|todo) service$`, w.requestsOps)
	sc.Step(`^the metrics include the families "([^"]*)"$`, w.metricsInclude)
	sc.Step(`^(\d+) edits of todo "([^"]*)" are sent at the same time by "([^"]*)" with the same version$`,
		w.editsAtOnce)
	sc.Step(`^"([^"]*)" moves the todos "([^"]*)" to "([^"]*)" at the same time$`, w.movesAtOnce)
	sc.Step(`^the "([^"]*)" column of project "([^"]*)" holds "([^"]*)" in one consistent order$`,
		w.consistentColumn)
}

func hasHeader(r *response, name string) error {
	if r.header.Get(name) == "" {
		return fmt.Errorf("no %s header: %s", name, r)
	}
	return nil
}

// sendsLogins sends the logins one after another and keeps every response. It
// never retries: the limit is what the scenario is about.
func (w *world) sendsLogins(n int, identifier func(int) string) error {
	w.all = nil
	for i := range n {
		res, err := send("POST", api("/auth/login"), "",
			map[string]string{"identifier": identifier(i), "password": "wrong-password"})
		if err != nil {
			return err
		}
		w.all, w.last = append(w.all, res), res
	}
	return nil
}

func (w *world) burst(name string, n int) error {
	u, err := w.session(name)
	if err != nil {
		return err
	}
	w.all, err = parallel(n, func(int) (*response, error) {
		return send("GET", api("/projects"), u.access, nil)
	})
	return err
}

func (w *world) requestsOps(path, service string) error {
	base := authOpsURL
	if service == "todo" {
		base = todoOpsURL
	}
	res, err := send("GET", base+path, "", nil)
	w.last = res
	return err
}

// metricsInclude looks for the "# TYPE" line of each family, so that a name in
// a label or a help text doesn't count.
func (w *world) metricsInclude(csv string) error {
	for _, family := range names(csv) {
		if !strings.Contains(string(w.last.body), "# TYPE "+family+" ") {
			return fmt.Errorf("no metric family %s in %s", family, w.last.url)
		}
	}
	return nil
}

func (w *world) editsAtOnce(n int, title, name string) error {
	u, err := w.session(name)
	if err != nil {
		return err
	}
	current, err := w.view(title)
	if err != nil {
		return err
	}
	t := w.todos[title]
	w.all, err = parallel(n, func(i int) (*response, error) {
		return send("PATCH", api("/todos/"+t.id), u.access,
			map[string]any{"version": version(current), "title": fmt.Sprintf("Edit %d", i)})
	})
	return err
}

func (w *world) movesAtOnce(name, csv, status string) error {
	u, err := w.session(name)
	if err != nil {
		return err
	}
	moved := names(csv)
	ids := make([]string, len(moved))
	for i, title := range moved {
		t, err := w.todo(title)
		if err != nil {
			return err
		}
		ids[i] = t.id
	}
	w.all, err = parallel(len(ids), func(i int) (*response, error) {
		return send("POST", api("/todos/"+ids[i]+"/move"), u.access, map[string]string{"status": status})
	})
	return err
}

// consistentColumn expects every todo once, at distinct rising positions, and
// the same order when the column is read again.
func (w *world) consistentColumn(status, project, csv string) error {
	p, err := w.project(project)
	if err != nil {
		return err
	}
	var first []string
	for range 2 {
		var column struct {
			Items []struct {
				Title    string
				Position int64
			}
		}
		err := w.must(p.owner, "GET", "/projects/"+p.id+"/todos?sort=position&status="+status, nil, &column)
		if err != nil {
			return err
		}
		var order []string
		for i, t := range column.Items {
			if i > 0 && t.Position <= column.Items[i-1].Position {
				return fmt.Errorf("positions don't rise: %v", column.Items)
			}
			order = append(order, t.Title)
		}
		if first != nil {
			return equal("order on the second read", first, order)
		}
		first = order
		want, got := names(csv), slices.Clone(order)
		slices.Sort(want)
		slices.Sort(got)
		if err := equal(status+" column", want, got); err != nil {
			return err
		}
	}
	return nil
}
