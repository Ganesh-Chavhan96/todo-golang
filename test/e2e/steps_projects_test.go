//go:build e2e

package e2e_test

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
)

func (w *world) projectSteps(sc *godog.ScenarioContext) {
	sc.Step(`^"([^"]*)" has a project "([^"]*)"$`, w.hasProject)
	sc.Step(`^"([^"]*)" has (\d+) projects$`, func(name string, n int) error {
		return w.manyProjects(name, n, nil)
	})
	sc.Step(`^"([^"]*)" is a collaborator on project "([^"]*)"$`, w.isCollaborator)
	sc.Step(`^"([^"]*)" has a pending invitation to project "([^"]*)"$`, w.hasInvitation)
	sc.Step(`^"([^"]*)" has (\d+) more pending invitations$`, w.moreInvitations)

	sc.Step(`^"([^"]*)" creates a project "([^"]*)" with description "([^"]*)"$`, w.createsProject)
	sc.Step(`^"([^"]*)" requests the project list$`, func(name string) error {
		u, err := w.session(name)
		if err != nil {
			return err
		}
		return w.list(u, "/projects")
	})
	sc.Step(`^"([^"]*)" requests project "([^"]*)"$`, func(name, project string) error {
		return w.onProject(name, "GET", project, "", nil)
	})
	sc.Step(`^"([^"]*)" requests a project that does not exist$`, func(name string) error {
		return w.act(name, "GET", "/projects/01932a6b-7c00-7000-8000-000000000000", nil)
	})
	sc.Step(`^"([^"]*)" renames project "([^"]*)" to "([^"]*)" with description "([^"]*)"$`, w.renamesProject)
	sc.Step(`^"([^"]*)" deletes project "([^"]*)"$`, func(name, project string) error {
		return w.onProject(name, "DELETE", project, "", nil)
	})
	sc.Step(`^"([^"]*)" requests the members of project "([^"]*)"$`, func(name, project string) error {
		return w.listOfProject(name, project, "/members", "")
	})
	sc.Step(`^"([^"]*)" lists members of project "([^"]*)" with "([^"]*)"$`, func(name, project, query string) error {
		return w.listOfProject(name, project, "/members", query)
	})
	sc.Step(`^"([^"]*)" removes "([^"]*)" from project "([^"]*)"$`, func(name, member, project string) error {
		m, err := w.register(member)
		if err != nil {
			return err
		}
		return w.onProject(name, "DELETE", project, "/members/"+m.id, nil)
	})
	sc.Step(`^"([^"]*)" leaves project "([^"]*)"$`, func(name, project string) error {
		return w.onProject(name, "POST", project, "/leave", nil)
	})
	sc.Step(`^"([^"]*)" invites "([^"]*)" to project "([^"]*)"$`, w.sendsInvitation)
	sc.Step(`^"([^"]*)" requests the invitations of project "([^"]*)"$`, func(name, project string) error {
		return w.listOfProject(name, project, "/invitations", "")
	})
	sc.Step(`^"([^"]*)" lists invitations of project "([^"]*)" with "([^"]*)"$`, func(name, project, query string) error {
		return w.listOfProject(name, project, "/invitations", query)
	})
	sc.Step(`^"([^"]*)" requests their invitation inbox$`, func(name string) error {
		u, err := w.session(name)
		if err != nil {
			return err
		}
		return w.list(u, "/invitations")
	})
	sc.Step(`^"([^"]*)" (accepts|declines) the invitation to project "([^"]*)"$`, w.answersInvitation)
	sc.Step(`^"([^"]*)" cancels the invitation for "([^"]*)" to project "([^"]*)"$`,
		func(name, invitee, project string) error {
			return w.onProject(name, "DELETE", project, "/invitations/"+w.invites[project][invitee], nil)
		})

	sc.Step(`^the project "([^"]*)" is shown to "([^"]*)" as "(private|shared)"$`, w.shownAs)
	sc.Step(`^"([^"]*)" has the role "([^"]*)" on project "([^"]*)"$`, w.hasRole)
	sc.Step(`^"([^"]*)" is not a member of project "([^"]*)"$`, func(name, project string) error {
		if err := w.onProject(name, "GET", project, "", nil); err != nil {
			return err
		}
		return w.requestFails(http.StatusNotFound, "not_found")
	})
	sc.Step(`^"([^"]*)" sees project "([^"]*)" with description "([^"]*)"$`, w.seesProject)
	sc.Step(`^the invitation inbox of "([^"]*)" contains project "([^"]*)"$`, w.inboxContains)
}

func (w *world) createProject(owner *user, name string) (*project, error) {
	var created struct{ ID string }
	err := w.must(owner, "POST", "/projects", map[string]string{"name": name}, &created)
	if err != nil {
		return nil, err
	}
	p := &project{id: created.ID, owner: owner}
	w.projects[name] = p
	return p, nil
}

func (w *world) hasProject(owner, name string) error {
	u, err := w.session(owner)
	if err != nil {
		return err
	}
	_, err = w.createProject(u, name)
	return err
}

// manyProjects creates n projects and calls then, if any, for each.
func (w *world) manyProjects(owner string, n int, then func(*user, *project) error) error {
	u, err := w.session(owner)
	if err != nil {
		return err
	}
	for i := range n {
		p, err := w.createProject(u, "Project "+strconv.Itoa(len(w.projects)+i))
		if err != nil {
			return err
		}
		if then != nil {
			if err := then(u, p); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *world) createsProject(name, projectName, description string) error {
	err := w.act(name, "POST", "/projects", map[string]string{"name": projectName, "description": description})
	if err != nil || !w.last.ok() {
		return err
	}
	var created struct{ ID string }
	if err := w.last.decode(&created); err != nil {
		return err
	}
	w.projects[projectName] = &project{id: created.ID, owner: w.users[name]}
	return nil
}

// onProject sends a request about a project, as the named user.
func (w *world) onProject(name, method, projectName, suffix string, body any) error {
	p, err := w.project(projectName)
	if err != nil {
		return err
	}
	return w.act(name, method, "/projects/"+p.id+suffix, body)
}

func (w *world) listOfProject(name, projectName, suffix, query string) error {
	p, err := w.project(projectName)
	if err != nil {
		return err
	}
	u, err := w.session(name)
	if err != nil {
		return err
	}
	return w.list(u, withQuery("/projects/"+p.id+suffix, query))
}

func (w *world) renamesProject(name, from, to, description string) error {
	err := w.onProject(name, "PATCH", from, "", map[string]string{"name": to, "description": description})
	if err == nil && w.last.ok() {
		w.projects[to] = w.projects[from]
	}
	return err
}

func (w *world) invite(p *project, projectName, invitee string) error {
	u, err := w.session(invitee)
	if err != nil {
		return err
	}
	var created struct{ ID string }
	err = w.must(p.owner, "POST", "/projects/"+p.id+"/invitations",
		map[string]string{"identifier": u.username}, &created)
	if err != nil {
		return err
	}
	w.remember(projectName, invitee, created.ID)
	return nil
}

func (w *world) remember(projectName, invitee, id string) {
	if w.invites[projectName] == nil {
		w.invites[projectName] = map[string]string{}
	}
	w.invites[projectName][invitee] = id
}

func (w *world) hasInvitation(invitee, projectName string) error {
	p, err := w.project(projectName)
	if err != nil {
		return err
	}
	return w.invite(p, projectName, invitee)
}

func (w *world) isCollaborator(name, projectName string) error {
	if err := w.hasInvitation(name, projectName); err != nil {
		return err
	}
	return w.must(w.users[name], "POST", "/invitations/"+w.invites[projectName][name]+"/accept", nil, nil)
}

// moreInvitations needs another project for each invitation. A second owner
// keeps the scenario's own project names free.
func (w *world) moreInvitations(invitee string, n int) error {
	u, err := w.session(invitee)
	if err != nil {
		return err
	}
	return w.manyProjects("dave", n, func(owner *user, p *project) error {
		return w.must(owner, "POST", "/projects/"+p.id+"/invitations",
			map[string]string{"identifier": u.username}, nil)
	})
}

func (w *world) sendsInvitation(name, identifier, projectName string) error {
	// The invitee of a scenario has to exist, except the one that must not.
	invitee, _, _ := strings.Cut(identifier, "@")
	if invitee != "nobody" {
		if _, err := w.register(invitee); err != nil {
			return err
		}
	}
	err := w.onProject(name, "POST", projectName, "/invitations", map[string]string{"identifier": w.unique(identifier)})
	if err != nil || !w.last.ok() {
		return err
	}
	var created struct{ ID string }
	if err := w.last.decode(&created); err != nil {
		return err
	}
	w.remember(projectName, invitee, created.ID)
	return nil
}

// answersInvitation answers the user's own invitation, or else the only one
// there is, which somebody else must not be able to answer.
func (w *world) answersInvitation(name, answer, projectName string) error {
	id, ok := w.invites[projectName][name]
	if !ok {
		for _, other := range w.invites[projectName] {
			id = other
		}
	}
	return w.act(name, "POST", "/invitations/"+id+"/"+strings.TrimSuffix(answer, "s"), nil)
}

func (w *world) viewProject(name, projectName string) (map[string]any, error) {
	if err := w.onProject(name, "GET", projectName, "", nil); err != nil {
		return nil, err
	}
	if !w.last.ok() {
		return nil, fmt.Errorf("want the project: %s", w.last)
	}
	return w.lastItem()
}

func (w *world) shownAs(projectName, name, visibility string) error {
	p, err := w.viewProject(name, projectName)
	if err != nil {
		return err
	}
	if p["shared"] != (visibility == "shared") {
		return fmt.Errorf("want %s: %s", visibility, w.last)
	}
	return nil
}

func (w *world) hasRole(name, role, projectName string) error {
	p, err := w.viewProject(name, projectName)
	if err != nil {
		return err
	}
	if p["role"] != role {
		return fmt.Errorf("want role %s: %s", role, w.last)
	}
	return nil
}

func (w *world) seesProject(name, projectName, description string) error {
	p, err := w.viewProject(name, projectName)
	if err != nil {
		return err
	}
	if p["name"] != projectName || p["description"] != description {
		return fmt.Errorf("want %q with %q: %s", projectName, description, w.last)
	}
	return nil
}

func (w *world) inboxContains(name, projectName string) error {
	items, err := w.listAll(w.users[name], "/invitations")
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(items, func(i item) bool { return i.ProjectName == projectName && i.Status == "pending" }) {
		return fmt.Errorf("no invitation to %q in %v", projectName, items)
	}
	return nil
}
