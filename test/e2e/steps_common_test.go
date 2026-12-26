//go:build e2e

package e2e_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/cucumber/godog"
)

func (w *world) commonSteps(sc *godog.ScenarioContext) {
	sc.Step(`^the request succeeds$`, w.requestSucceeds)
	sc.Step(`^every request succeeds$`, w.everyRequestSucceeds)
	sc.Step(`^exactly (one|\d+) requests? succeeds?$`, w.exactlySucceed)
	sc.Step(`^the request fails with status (\d+) and error code "([^"]*)"$`, w.requestFails)
	sc.Step(`^exactly (one|\d+) requests? fails? with status (\d+) and error code "([^"]*)"$`, w.exactlyFail)
	sc.Step(`^at least one response fails with status (\d+) and error code "([^"]*)"$`, w.someFail)
	sc.Step(`^the error details name the field "([^"]*)"$`, w.detailsNameField)
	sc.Step(`^the list contains exactly "([^"]*)"$`, w.listContainsExactly)
	sc.Step(`^the list is in the order "([^"]*)"$`, w.listInOrder)
	sc.Step(`^the page contains (\d+) items$`, w.pageContains)
	sc.Step(`^the response contains a next cursor$`, w.hasNextCursor)
	sc.Step(`^"([^"]*)" requests the next page$`, w.nextPage)
	sc.Step(`^no item appears on more than one page$`, w.noRepeats)
	sc.Step(`^(\d+) distinct items are returned$`, w.distinctItems)
}

func (w *world) requestSucceeds() error {
	if w.last == nil || !w.last.ok() {
		return fmt.Errorf("want success: %v", w.last)
	}
	return nil
}

func (w *world) everyRequestSucceeds() error {
	for _, r := range w.all {
		if !r.ok() {
			return fmt.Errorf("want success: %s", r)
		}
	}
	if len(w.all) == 0 {
		return fmt.Errorf("no requests were sent")
	}
	return nil
}

func number(s string) int {
	if s == "one" {
		return 1
	}
	var n int
	_, _ = fmt.Sscan(s, &n)
	return n
}

// matching returns how many of the responses of the last step match.
func (w *world) matching(match func(*response) bool) (n int, summary string) {
	var b strings.Builder
	for _, r := range w.all {
		if match(r) {
			n++
		}
		fmt.Fprintf(&b, "\n  %s", r)
	}
	return n, b.String()
}

func (w *world) exactlySucceed(want string) error {
	if n, all := w.matching((*response).ok); n != number(want) {
		return fmt.Errorf("want %s successes, got %d:%s", want, n, all)
	}
	return nil
}

func failed(status int, code string) func(*response) bool {
	return func(r *response) bool { return r.status == status && r.errorCode() == code }
}

func (w *world) requestFails(status int, code string) error {
	if w.last == nil || !failed(status, code)(w.last) {
		return fmt.Errorf("want %d %s: %v", status, code, w.last)
	}
	return nil
}

func (w *world) exactlyFail(want string, status int, code string) error {
	if n, all := w.matching(failed(status, code)); n != number(want) {
		return fmt.Errorf("want %s of %d %s, got %d:%s", want, status, code, n, all)
	}
	return nil
}

func (w *world) someFail(status int, code string) error {
	if n, all := w.matching(failed(status, code)); n == 0 {
		return fmt.Errorf("want a %d %s:%s", status, code, all)
	}
	return nil
}

func (w *world) detailsNameField(field string) error {
	var e struct {
		Error struct {
			Details []struct{ Field string }
		}
	}
	if err := w.last.decode(&e); err != nil {
		return err
	}
	for _, d := range e.Error.Details {
		if d.Field == field {
			return nil
		}
	}
	return fmt.Errorf("field %q is not in the details: %s", field, w.last)
}

func names(csv string) []string {
	if csv == "" {
		return nil
	}
	return strings.Split(csv, ", ")
}

func (w *world) labels() ([]string, error) {
	var p page
	if err := json.Unmarshal(w.last.body, &p); err != nil || !w.last.ok() {
		return nil, fmt.Errorf("want a list: %s", w.last)
	}
	out := make([]string, len(p.Items))
	for i, it := range p.Items {
		out[i] = w.label(it)
	}
	return out, nil
}

func (w *world) listContainsExactly(csv string) error {
	got, err := w.labels()
	if err != nil {
		return err
	}
	want := names(csv)
	slices.Sort(got)
	slices.Sort(want)
	return equal("list", want, got)
}

func (w *world) listInOrder(csv string) error {
	got, err := w.labels()
	if err != nil {
		return err
	}
	return equal("list", names(csv), got)
}

func equal[T comparable](what string, want, got []T) error {
	if !slices.Equal(want, got) {
		return fmt.Errorf("%s: want %v, got %v", what, want, got)
	}
	return nil
}

func (w *world) pageContains(n int) error {
	got, err := w.labels()
	if err != nil {
		return err
	}
	if len(got) != n {
		return fmt.Errorf("want %d items, got %d: %s", n, len(got), w.last)
	}
	return nil
}

func (w *world) hasNextCursor() error {
	if w.listing.cursor == "" {
		return fmt.Errorf("no next cursor: %s", w.last)
	}
	return nil
}

func (w *world) nextPage(string) error {
	if err := w.hasNextCursor(); err != nil {
		return err
	}
	return w.readPage(withQuery(w.listing.path, "cursor="+w.listing.cursor))
}

func distinct(ids []string) int {
	s := slices.Clone(ids)
	slices.Sort(s)
	return len(slices.Compact(s))
}

func (w *world) noRepeats() error {
	if n := len(w.listing.ids); n != distinct(w.listing.ids) {
		return fmt.Errorf("%d items, %d distinct", n, distinct(w.listing.ids))
	}
	return nil
}

func (w *world) distinctItems(n int) error {
	if got := distinct(w.listing.ids); got != n {
		return fmt.Errorf("want %d distinct items, got %d", n, got)
	}
	return nil
}
