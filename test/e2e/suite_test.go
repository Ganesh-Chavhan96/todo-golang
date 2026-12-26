//go:build e2e

// Package e2e_test runs the Gherkin features against a running Compose stack.
// See README.md.
package e2e_test

import (
	"os"
	"testing"

	"github.com/cucumber/godog"
)

const (
	// serviceLevel scenarios need time control, fault injection or other limits
	// than the stack has. Lower-level tests cover them, see README.md.
	serviceLevel = "@service-level"
	// s6 scenarios wait for the events stage.
	s6 = "@s6"
)

func TestFeatures(t *testing.T) {
	tags := env("E2E_TAGS", "~"+serviceLevel+" && ~"+s6)
	logCounts(t)

	suite := godog.TestSuite{
		ScenarioInitializer: initScenario,
		Options: &godog.Options{
			Format:      env("E2E_FORMAT", "progress"),
			Paths:       []string{"features"},
			Tags:        tags,
			Concurrency: 4,
			Strict:      true,
			TestingT:    t,
		},
	}
	if status := suite.Run(); status != 0 {
		t.Fatalf("godog exited with status %d", status)
	}
	// A filtered run can't be expected to reach every endpoint.
	if os.Getenv("E2E_TAGS") == "" {
		checkCoverage(t)
	}
}

// logCounts reports how many scenarios run and how many are left out, and why.
func logCounts(t *testing.T) {
	t.Helper()
	count := func(tags string) int {
		suite := godog.TestSuite{Options: &godog.Options{Paths: []string{"features"}, Tags: tags}}
		features, err := suite.RetrieveFeatures()
		if err != nil {
			t.Fatalf("read features: %v", err)
		}
		n := 0
		for _, f := range features {
			n += len(f.Pickles)
		}
		return n
	}
	t.Logf("scenarios: %d run, %d skipped %s, %d %s",
		count("~"+serviceLevel+" && ~"+s6),
		count(s6+" && ~"+serviceLevel), s6,
		count(serviceLevel), serviceLevel)
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func initScenario(sc *godog.ScenarioContext) {
	w := newWorld()
	w.commonSteps(sc)
	w.authSteps(sc)
	w.projectSteps(sc)
	w.todoSteps(sc)
	w.trashSteps(sc)
	w.activitySteps(sc)
	w.platformSteps(sc)
}
