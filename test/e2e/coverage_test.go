//go:build e2e

package e2e_test

import (
	"bufio"
	"os"
	"regexp"
	"strings"
	"testing"
)

// notYet lists the operations whose scenarios are tagged @s6.
var notYet = map[string]bool{"GET /api/v1/projects/{id}/activity": true}

var parameter = regexp.MustCompile(`\\\{[a-z]+\\\}`)

// checkCoverage fails for every operation of the OpenAPI files that no request
// of the run reached with success.
func checkCoverage(t *testing.T) {
	t.Helper()
	var paths []string
	reached.Range(func(k, _ any) bool {
		paths = append(paths, k.(string))
		return true
	})
	total := 0
	for _, file := range []string{"../../api/openapi/auth.yaml", "../../api/openapi/todo.yaml"} {
		for _, operation := range operations(t, file) {
			total++
			if notYet[operation] {
				continue
			}
			pattern := regexp.MustCompile("^" + parameter.ReplaceAllString(regexp.QuoteMeta(operation), "[^/]+") + "$")
			covered := false
			for _, p := range paths {
				covered = covered || pattern.MatchString(p)
			}
			if !covered {
				t.Errorf("no successful request for %s of %s", operation, file)
			}
		}
	}
	// Guards the parser below against a change of the files' layout.
	if total < 40 {
		t.Errorf("found only %d operations in the OpenAPI files", total)
	}
}

// operations reads "METHOD /path" from the paths of an OpenAPI file.
func operations(t *testing.T, file string) []string {
	t.Helper()
	f, err := os.Open(file) // #nosec G304 -- one of the two spec files above
	if err != nil {
		t.Fatalf("open spec: %v", err)
	}
	defer func() { _ = f.Close() }()

	var out []string
	path := ""
	method := regexp.MustCompile(`^    (get|put|post|patch|delete):\s*$`)
	for s := bufio.NewScanner(f); s.Scan(); {
		line := s.Text()
		if strings.HasPrefix(line, "  /") {
			path = strings.TrimSuffix(strings.TrimSpace(line), ":")
		} else if m := method.FindStringSubmatch(line); m != nil && path != "" {
			out = append(out, strings.ToUpper(m[1])+" "+path)
		}
	}
	return out
}
