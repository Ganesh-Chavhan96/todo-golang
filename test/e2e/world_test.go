//go:build e2e

package e2e_test

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// world is the state of one scenario. Feature files use fixed names, such as
// "alice"; on the wire every user gets a suffix, so that scenarios are isolated
// and the suite can run again against the same data.
type world struct {
	suffix   string
	users    map[string]*user
	projects map[string]*project
	todos    map[string]*todo
	subtasks map[string]subtask
	// invites maps a project name and an invitee to the invitation ID.
	invites map[string]map[string]string

	last *response
	all  []*response // responses of a step that sends several requests

	listing listing
}

type user struct {
	name, id, email, username, password string
	access, refresh                     string
	previousRefresh                     string
	second                              *tokens
	read                                *todo // the todo this user read last
}

type tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
}

type project struct {
	id    string
	owner *user
}

type todo struct {
	id, title, project string
	version            int
}

type subtask struct{ id, todo string }

// listing is the paginated list the scenario is reading.
type listing struct {
	as     *user
	path   string
	cursor string
	ids    []string // of every page read so far
}

func newWorld() *world {
	return &world{
		suffix:   strings.ToLower(rand.Text()[:8]),
		users:    map[string]*user{},
		projects: map[string]*project{},
		todos:    map[string]*todo{},
		subtasks: map[string]subtask{},
		invites:  map[string]map[string]string{},
	}
}

// unique adds the scenario's suffix to an email or a username. It keeps the
// case, so that "ALICE@example.com" still collides with "alice@example.com".
func (w *world) unique(identifier string) string {
	if identifier == "" {
		return ""
	}
	local, domain, isEmail := strings.Cut(identifier, "@")
	local += "_" + w.suffix
	if isEmail {
		return local + "@" + domain
	}
	return local
}

func (w *world) plain(identifier string) string {
	return strings.ReplaceAll(identifier, "_"+w.suffix, "")
}

// register returns the registered user of this name, registering it if needed.
func (w *world) register(name string) (*user, error) {
	if u := w.users[name]; u != nil {
		return u, nil
	}
	u := &user{
		name: name, username: w.unique(name), email: w.unique(name + "@example.com"),
		password: name + "-Passw0rd!",
	}
	res, err := sendPatiently("POST", api("/auth/register"), "",
		map[string]string{"email": u.email, "username": u.username, "password": u.password})
	if err != nil {
		return nil, err
	}
	var created struct{ ID string }
	if err := expect(res, http.StatusCreated, &created); err != nil {
		return nil, err
	}
	u.id = created.ID
	w.users[name] = u
	return u, nil
}

// session returns the user of this name, registered and logged in.
func (w *world) session(name string) (*user, error) {
	u, err := w.register(name)
	if err != nil || u.access != "" {
		return u, err
	}
	t, err := login(u.username, u.password)
	if err != nil {
		return nil, err
	}
	u.access, u.refresh = t.Access, t.Refresh
	return u, nil
}

func login(identifier, password string) (*tokens, error) {
	res, err := sendPatiently("POST", api("/auth/login"), "",
		map[string]string{"identifier": identifier, "password": password})
	if err != nil {
		return nil, err
	}
	t := &tokens{}
	return t, expect(res, http.StatusOK, t)
}

func api(path string) string { return baseURL + "/api/v1" + path }

func expect(res *response, status int, v any) error {
	if res.status != status {
		return fmt.Errorf("want status %d: %s", status, res)
	}
	if v == nil {
		return nil
	}
	return res.decode(v)
}

// call sends a request as the user and keeps the response. A nil user is a
// visitor.
func (w *world) call(as *user, method, path string, body any) error {
	token := ""
	if as != nil {
		token = as.access
	}
	res, err := sendPatiently(method, api(path), token, body)
	w.last = res
	return err
}

// act is call by a logged-in user of this name.
func (w *world) act(name, method, path string, body any) error {
	u, err := w.session(name)
	if err != nil {
		return err
	}
	return w.call(u, method, path, body)
}

// must is act for a step that sets up state: the request has to succeed.
func (w *world) must(as *user, method, path string, body, v any) error {
	res, err := sendPatiently(method, api(path), as.access, body)
	if err != nil {
		return err
	}
	if !res.ok() {
		return fmt.Errorf("setup failed: %s", res)
	}
	if v == nil {
		return nil
	}
	return res.decode(v)
}

// item is the union of the fields of the listed resources that steps look at.
type item struct {
	ID          string
	EventID     string `json:"event_id"`
	Name        string
	Title       string
	Status      string
	ProjectName string `json:"project_name"`
	Type        string
	ActorID     string `json:"actor_id"`
	User        struct {
		ID, Username string
	}
	Invitee struct{ Username string }
}

func (i item) key() string {
	switch {
	case i.ID != "":
		return i.ID
	case i.EventID != "":
		return i.EventID
	}
	return i.User.ID
}

type page struct {
	Items      []item
	NextCursor *string `json:"next_cursor"`
}

func (w *world) label(i item) string {
	switch {
	case i.Title != "":
		return i.Title
	case i.Name != "":
		return i.Name
	case i.User.Username != "":
		return w.plain(i.User.Username)
	}
	return w.plain(i.Invitee.Username)
}

// list reads the first page of a list and remembers it.
func (w *world) list(as *user, path string) error {
	w.listing = listing{as: as, path: path}
	return w.readPage(path)
}

func (w *world) readPage(path string) error {
	if err := w.call(w.listing.as, "GET", path, nil); err != nil {
		return err
	}
	if !w.last.ok() {
		return nil
	}
	var p page
	if err := w.last.decode(&p); err != nil {
		return err
	}
	w.listing.cursor = ""
	if p.NextCursor != nil {
		w.listing.cursor = *p.NextCursor
	}
	for _, i := range p.Items {
		w.listing.ids = append(w.listing.ids, i.key())
	}
	return nil
}

func withQuery(path, query string) string {
	if query == "" {
		return path
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + query
}

// listAll reads every page of a list.
func (w *world) listAll(as *user, path string) ([]item, error) {
	var all []item
	next := path
	for {
		var p page
		if err := w.must(as, "GET", next, nil, &p); err != nil {
			return nil, err
		}
		all = append(all, p.Items...)
		if p.NextCursor == nil {
			return all, nil
		}
		next = withQuery(path, "cursor="+url.QueryEscape(*p.NextCursor))
	}
}

func (w *world) project(name string) (*project, error) {
	if p := w.projects[name]; p != nil {
		return p, nil
	}
	return nil, fmt.Errorf("unknown project %q", name)
}

func (w *world) todo(title string) (*todo, error) {
	if t := w.todos[title]; t != nil {
		return t, nil
	}
	return nil, fmt.Errorf("unknown todo %q", title)
}

func (w *world) subtask(title string) (subtask, error) {
	if s, ok := w.subtasks[title]; ok {
		return s, nil
	}
	return subtask{}, fmt.Errorf("unknown subtask %q", title)
}

// lastItem decodes the resource in the last response.
func (w *world) lastItem() (map[string]any, error) {
	m := map[string]any{}
	if w.last == nil {
		return nil, fmt.Errorf("no request was sent")
	}
	if err := json.Unmarshal(w.last.body, &m); err != nil {
		return nil, fmt.Errorf("decode response: %w: %s", err, w.last)
	}
	return m, nil
}
