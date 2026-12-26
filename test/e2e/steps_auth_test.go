//go:build e2e

package e2e_test

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/cucumber/godog"
)

func (w *world) authSteps(sc *godog.ScenarioContext) {
	sc.Step(`^"([^"]*)" is a registered user$`, func(name string) error {
		_, err := w.register(name)
		return err
	})
	sc.Step(`^"([^"]*)" is logged in$`, func(name string) error {
		_, err := w.session(name)
		return err
	})
	sc.Step(`^"([^"]*)" has a second session$`, w.secondSession)
	sc.Step(`^"([^"]*)" has refreshed the session$`, w.hasRefreshed)
	sc.Step(`^"([^"]*)" has logged out$`, w.hasLoggedOut)

	sc.Step(`^"([^"]*)" registers with email "([^"]*)", username "([^"]*)" and password "([^"]*)"$`, w.registers)
	sc.Step(`^"([^"]*)" logs in$`, w.logsIn)
	sc.Step(`^"([^"]*)" logs in with identifier "([^"]*)" and password "([^"]*)"$`,
		func(name, identifier, password string) error {
			return w.logsInWith(w.users[name], identifier, password)
		})
	sc.Step(`^a visitor logs in with identifier "([^"]*)" and password "([^"]*)"$`,
		func(identifier, password string) error { return w.logsInWith(nil, identifier, password) })
	sc.Step(`^a visitor requests the public signing keys$`, func() error {
		return w.call(nil, "GET", "/auth/.well-known/jwks.json", nil)
	})
	sc.Step(`^a visitor requests the project list$`, func() error { return w.call(nil, "GET", "/projects", nil) })
	sc.Step(`^"([^"]*)" refreshes the session$`, func(name string) error {
		u := w.users[name]
		return w.refresh(&u.refresh, &u.access, &u.previousRefresh)
	})
	sc.Step(`^"([^"]*)" refreshes the session with the previous refresh token$`, func(name string) error {
		return w.call(nil, "POST", "/auth/refresh",
			map[string]string{"refresh_token": w.users[name].previousRefresh})
	})
	sc.Step(`^"([^"]*)" refreshes the second session$`, func(name string) error {
		t := w.users[name].second
		return w.refresh(&t.Refresh, &t.Access, nil)
	})
	sc.Step(`^"([^"]*)" logs out$`, w.logsOut)
	sc.Step(`^"([^"]*)" requests their profile$`, func(name string) error {
		return w.act(name, "GET", "/auth/me", nil)
	})
	sc.Step(`^"([^"]*)" changes their display name to "([^"]*)"$`, func(name, display string) error {
		return w.act(name, "PATCH", "/auth/me", map[string]string{"display_name": display})
	})
	sc.Step(`^"([^"]*)" changes their password from "([^"]*)" to "([^"]*)"$`, w.changesPassword)

	sc.Step(`^the response does not contain a password or password hash$`, w.noPassword)
	sc.Step(`^the response contains an access token and a refresh token$`, w.hasTokens)
	sc.Step(`^the refresh token differs from the previous refresh token$`, w.refreshRotated)
	sc.Step(`^the access token of "([^"]*)" verifies against the public signing keys$`, w.tokenVerifies)
	sc.Step(`^the profile has email "([^"]*)" and username "([^"]*)"$`, func(email, username string) error {
		return w.profileHas(map[string]string{"email": w.unique(email), "username": w.unique(username)})
	})
	sc.Step(`^the profile has display name "([^"]*)"$`, func(display string) error {
		return w.profileHas(map[string]string{"display_name": display})
	})
}

func (w *world) secondSession(name string) error {
	u, err := w.session(name)
	if err != nil {
		return err
	}
	u.second, err = login(u.username, u.password)
	return err
}

func (w *world) refresh(refresh, access, previous *string) error {
	if err := w.call(nil, "POST", "/auth/refresh", map[string]string{"refresh_token": *refresh}); err != nil {
		return err
	}
	if !w.last.ok() {
		return nil
	}
	var t tokens
	if err := w.last.decode(&t); err != nil {
		return err
	}
	if previous != nil {
		*previous = *refresh
	}
	*access, *refresh = t.Access, t.Refresh
	return nil
}

func (w *world) hasRefreshed(name string) error {
	u, err := w.session(name)
	if err != nil {
		return err
	}
	if err := w.refresh(&u.refresh, &u.access, &u.previousRefresh); err != nil {
		return err
	}
	return w.requestSucceeds()
}

func (w *world) logsOut(name string) error {
	u, err := w.session(name)
	if err != nil {
		return err
	}
	return w.call(u, "POST", "/auth/logout", map[string]string{"refresh_token": u.refresh})
}

func (w *world) hasLoggedOut(name string) error {
	if err := w.logsOut(name); err != nil {
		return err
	}
	return expect(w.last, http.StatusNoContent, nil)
}

func (w *world) registers(name, email, username, password string) error {
	if strings.Contains(email, "@") {
		email = w.unique(email)
	}
	body := map[string]string{"email": email, "username": w.unique(username), "password": password}
	if err := w.call(nil, "POST", "/auth/register", body); err != nil {
		return err
	}
	if w.last.status != http.StatusCreated {
		return nil
	}
	var created struct{ ID string }
	if err := w.last.decode(&created); err != nil {
		return err
	}
	w.users[name] = &user{name: name, id: created.ID, email: email, username: body["username"], password: password}
	return nil
}

func (w *world) logsInWith(u *user, identifier, password string) error {
	err := w.call(nil, "POST", "/auth/login",
		map[string]string{"identifier": w.unique(identifier), "password": password})
	if err != nil || u == nil || !w.last.ok() {
		return err
	}
	var t tokens
	if err := w.last.decode(&t); err != nil {
		return err
	}
	u.access, u.refresh, u.password = t.Access, t.Refresh, password
	return nil
}

func (w *world) logsIn(name string) error {
	u, err := w.register(name)
	if err != nil {
		return err
	}
	return w.logsInWith(u, name, u.password)
}

func (w *world) changesPassword(name, from, to string) error {
	err := w.act(name, "POST", "/auth/me/password",
		map[string]string{"current_password": from, "new_password": to})
	if err == nil && w.last.ok() {
		w.users[name].password = to
	}
	return err
}

func (w *world) noPassword() error {
	if strings.Contains(strings.ToLower(string(w.last.body)), "passw") ||
		strings.Contains(string(w.last.body), "$argon") {
		return fmt.Errorf("the response mentions a password: %s", w.last)
	}
	return nil
}

func (w *world) hasTokens() error {
	var t tokens
	if err := w.last.decode(&t); err != nil {
		return err
	}
	if t.Access == "" || t.Refresh == "" {
		return fmt.Errorf("missing tokens: %s", w.last)
	}
	return nil
}

func (w *world) refreshRotated() error {
	for _, u := range w.users {
		if u.previousRefresh != "" && u.previousRefresh == u.refresh {
			return fmt.Errorf("the refresh token of %s did not change", u.name)
		}
	}
	return w.hasTokens()
}

func (w *world) tokenVerifies(name string) error {
	var jwks struct {
		Keys []struct{ Kid, X string }
	}
	if err := w.last.decode(&jwks); err != nil {
		return err
	}
	parts := strings.Split(w.users[name].access, ".")
	if len(parts) != 3 {
		return fmt.Errorf("the access token is not a JWT")
	}
	var header struct{ Alg, Kid string }
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return fmt.Errorf("decode header: %w", err)
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return fmt.Errorf("parse header: %w", err)
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return fmt.Errorf("decode signature: %w", err)
	}
	for _, k := range jwks.Keys {
		if k.Kid != header.Kid {
			continue
		}
		public, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil || len(public) != ed25519.PublicKeySize {
			return fmt.Errorf("bad public key %q", k.Kid)
		}
		if header.Alg != "EdDSA" || !ed25519.Verify(public, []byte(parts[0]+"."+parts[1]), signature) {
			return fmt.Errorf("the signature doesn't verify with key %q", k.Kid)
		}
		return nil
	}
	return fmt.Errorf("key %q is not published: %s", header.Kid, w.last)
}

func (w *world) profileHas(want map[string]string) error {
	got, err := w.lastItem()
	if err != nil {
		return err
	}
	for field, value := range want {
		if got[field] != value {
			return fmt.Errorf("%s: want %q: %s", field, value, w.last)
		}
	}
	return nil
}
