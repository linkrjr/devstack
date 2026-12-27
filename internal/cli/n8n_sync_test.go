package cli

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// n8nSync records what the n8n credentials step was asked to add.
type n8nSync struct {
	calls int
	n8n   config.Resolved
	creds []stack.N8NCredential
}

func (s *n8nSync) names() string {
	var out []string
	for _, c := range s.creds {
		out = append(out, c.Name)
	}
	return strings.Join(out, ",")
}

func withN8NSync(t *testing.T, err error, lines ...string) *n8nSync {
	t.Helper()
	s := &n8nSync{}
	addN8NCredentials = func(_ context.Context, _ string, n8n config.Resolved, creds []stack.N8NCredential, progress io.Writer) error {
		s.calls++
		s.n8n, s.creds = n8n, creds
		for _, l := range lines {
			io.WriteString(progress, l+"\n")
		}
		return err
	}
	t.Cleanup(func() { addN8NCredentials = realAddN8NCredentials })
	return s
}

func TestUpAddsN8NCredentialsForTheRunningServicesWhenN8NRuns(t *testing.T) {
	inProject(t, "")
	withContainers(healthy("n8n"), healthy("postgres"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{"n8n": {Version: "3.7.6", Credentials: map[string]string{"email": "me@example.com"}}})
	s := withN8NSync(t, nil, `n8n: added credential "postgres"`, `n8n: added credential "redis"`)
	code, out, errOut := run("up", "postgres", "redis")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if s.calls != 1 || s.names() != "postgres,redis" {
		t.Errorf("calls=%d credentials=%q", s.calls, s.names())
	}
	if !strings.Contains(out, "n8n: added credential \"postgres\"\nn8n: added credential \"redis\"\n") {
		t.Errorf("output = %q", out)
	}
	// It logs in as the owner n8n was created with, at its proxy URL.
	if s.n8n.Values.Cred["email"] != "me@example.com" || s.n8n.Values.Cred["password"] != "Devstack-admin1" || !strings.HasPrefix(s.n8n.Values.URL["ui"], "http://n8n.") {
		t.Errorf("n8n = %+v", s.n8n.Values)
	}
}

func TestUpAddsN8NCredentialsEvenWhenThatUpDidNotStartN8N(t *testing.T) {
	call := inProject(t, "")
	withContainers(healthy("n8n"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{})
	s := withN8NSync(t, nil)
	run("up", "redis")
	if len(call.names) != 1 || call.names[0] != "redis" {
		t.Fatalf("started %v", call.names)
	}
	if s.calls != 1 {
		t.Errorf("credentials step ran %d times", s.calls)
	}
}

func TestUpTakesTheN8NPasswordFromDevstackYAML(t *testing.T) {
	inProject(t, "services:\n  n8n:\n    credentials:\n      password: Secret-pass1\n")
	withContainers(healthy("n8n"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{})
	s := withN8NSync(t, nil)
	run("up", "redis")
	if s.n8n.Values.Cred["password"] != "Secret-pass1" {
		t.Errorf("password = %q", s.n8n.Values.Cred["password"])
	}
}

func TestUpSkipsTheN8NCredentialsWhenN8NIsNotRunning(t *testing.T) {
	for name, cs := range map[string][]stack.Container{
		"no n8n":      {healthy("postgres")},
		"n8n stopped": {{Service: "n8n", State: "exited"}, healthy("postgres")},
	} {
		inProject(t, "")
		withContainers(cs...)
		withRecorded(t, map[string]stack.Settings{})
		s := withN8NSync(t, nil)
		run("up", "redis")
		if s.calls != 0 {
			t.Errorf("%s: credentials step ran", name)
		}
	}
}

func TestUpExitsWithAnErrorWhenAnN8NCredentialCannotBeAdded(t *testing.T) {
	inProject(t, "")
	withContainers(healthy("n8n"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{})
	withN8NSync(t, errors.New(`n8n: cannot add credential "redis": boom`))
	code, _, errOut := run("up", "redis")
	if code != 1 || !strings.Contains(errOut, `devstack: n8n: cannot add credential "redis": boom`) {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestUpPointsTheN8NOllamaCredentialAtTheHostOllamaThatDevstackYAMLRunsOnTheHost(t *testing.T) {
	inProject(t, "services:\n  ollama:\n    host: true\n    ports:\n      api: 11500\n")
	withContainers(healthy("n8n"))
	withRecorded(t, map[string]stack.Settings{})
	old := hostOllamaReachable
	hostOllamaReachable = func(context.Context, int) bool { return true }
	t.Cleanup(func() { hostOllamaReachable = old })
	s := withN8NSync(t, nil)
	run("up", "redis")
	var base any
	for _, c := range s.creds {
		if c.Name == "ollama" {
			base = c.Data["baseUrl"]
		}
	}
	if base != "http://host.docker.internal:11500" {
		t.Errorf("credentials %q, ollama baseUrl %v", s.names(), base)
	}
}
