package stack

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

var validProjectName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

func TestProjectNameIsNamedAfterTheFolder(t *testing.T) {
	if got := ProjectName("/home/me/My App_2"); !strings.HasPrefix(got, "devstack-my-app_2-") {
		t.Errorf("ProjectName = %q, want prefix devstack-my-app_2-", got)
	}
}

func TestProjectNameIsAValidComposeName(t *testing.T) {
	for _, dir := range []string{"/x/Ünï cøde!!", "/x/---", "/", "/x/UPPER"} {
		if got := ProjectName(dir); !validProjectName.MatchString(got) {
			t.Errorf("ProjectName(%q) = %q, not a valid compose project name", dir, got)
		}
	}
}

func TestProjectNameIsStableForTheSameFolder(t *testing.T) {
	if a, b := ProjectName("/work/api"), ProjectName("/work/api"); a != b {
		t.Errorf("same folder gave %q and %q", a, b)
	}
}

func TestProjectNameDiffersForSameFolderNameInDifferentParents(t *testing.T) {
	if a, b := ProjectName("/work/a/api"), ProjectName("/work/b/api"); a == b {
		t.Errorf("both folders got %q, their stacks would share containers and data", a)
	}
}

func TestProjectNameIsTheSameWhenTheFolderIsReachedThroughASymlink(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if a, b := ProjectName(real), ProjectName(link); a != b {
		t.Errorf("real folder gave %q, symlink gave %q, one folder must be one stack", a, b)
	}
}

func TestCheckDockerFailsNamingNotInstalledWhenBinaryIsMissing(t *testing.T) {
	lookPath := func(string) (string, error) { return "", errors.New("not found") }
	err := check(context.Background(), lookPath, nil)
	if err == nil || !strings.Contains(err.Error(), "not installed") || !strings.Contains(err.Error(), "OrbStack") {
		t.Errorf("error = %v, want 'not installed' with a hint to install a runtime", err)
	}
}

func TestCheckDockerFailsNamingNotRunningWhenDaemonDoesNotAnswer(t *testing.T) {
	lookPath := func(string) (string, error) { return "/usr/bin/docker", nil }
	run := func(context.Context, string, io.Reader, io.Writer, io.Writer, ...string) error {
		return errors.New("exit 1")
	}
	err := check(context.Background(), lookPath, run)
	if err == nil || !strings.Contains(err.Error(), "not running") || !strings.Contains(err.Error(), "start Docker Desktop, OrbStack or Colima") {
		t.Errorf("error = %v, want 'not running' with a hint to start a runtime", err)
	}
}

func TestCheckDockerPassesWhenDaemonAnswers(t *testing.T) {
	lookPath := func(string) (string, error) { return "/usr/bin/docker", nil }
	var got [][]string
	run := func(_ context.Context, _ string, _ io.Reader, _, _ io.Writer, args ...string) error {
		got = append(got, args)
		return nil
	}
	if err := check(context.Background(), lookPath, run); err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"info"}, {"compose", "version"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("ran docker %v, want %v", got, want)
	}
}

func TestCheckDockerFailsNamingTheComposePluginWhenItIsMissing(t *testing.T) {
	lookPath := func(string) (string, error) { return "/usr/bin/docker", nil }
	run := func(_ context.Context, _ string, _ io.Reader, _, _ io.Writer, args ...string) error {
		if args[0] == "compose" {
			return errors.New("exit 1")
		}
		return nil
	}
	err := check(context.Background(), lookPath, run)
	if err == nil || !strings.Contains(err.Error(), "docker compose is not installed") || !strings.Contains(err.Error(), "install") {
		t.Errorf("error = %v, want 'docker compose is not installed' with a fix", err)
	}
}

func TestCheckDockerGivesTheDaemonProbeATimeoutSoAStuckDaemonStillGetsAMessage(t *testing.T) {
	lookPath := func(string) (string, error) { return "/usr/bin/docker", nil }
	var left time.Duration
	run := func(ctx context.Context, _ string, _ io.Reader, _, _ io.Writer, args ...string) error {
		if deadline, ok := ctx.Deadline(); ok && args[0] == "info" {
			left = time.Until(deadline)
		}
		return nil
	}
	_ = check(context.Background(), lookPath, run)
	if left <= 0 || left > 15*time.Second {
		t.Errorf("docker info ran with %v left, want a timeout of about 10s", left)
	}
}

type call struct {
	dir   string
	stdin string
	args  []string
}

func recorder(c *call) runner {
	return func(_ context.Context, dir string, stdin io.Reader, _, _ io.Writer, args ...string) error {
		c.dir, c.args = dir, args
		if stdin != nil {
			b, _ := io.ReadAll(stdin)
			c.stdin = string(b)
		}
		return nil
	}
}

func TestComposeScopesEveryCommandToTheProjectName(t *testing.T) {
	var c call
	s := Stack{Name: "devstack-api-abc123", run: recorder(&c)}
	if err := s.Compose(context.Background(), nil, io.Discard, io.Discard, "down"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"compose", "-p", "devstack-api-abc123", "down"}; !reflect.DeepEqual(c.args, want) {
		t.Errorf("args = %v, want %v", c.args, want)
	}
}

func TestComposePipesTheDefinitionOnStdinInsteadOfWritingAFile(t *testing.T) {
	var c call
	s := Stack{Name: "p", run: recorder(&c)}
	if err := s.Compose(context.Background(), []byte(`{"services":{}}`), io.Discard, io.Discard, "up", "-d"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"compose", "-p", "p", "-f", "-", "up", "-d"}; !reflect.DeepEqual(c.args, want) {
		t.Errorf("args = %v, want %v", c.args, want)
	}
	if c.stdin != `{"services":{}}` {
		t.Errorf("stdin = %q", c.stdin)
	}
}

func TestComposeRunsOutsideTheProjectFolderSoItsOwnComposeFilesAreIgnored(t *testing.T) {
	var c call
	s := Stack{Name: "p", run: recorder(&c)}
	_ = s.Compose(context.Background(), nil, io.Discard, io.Discard, "ps")
	if c.dir == "" {
		t.Error("compose ran in the caller's working directory")
	}
}

func TestComposeReturnsTheRunnerError(t *testing.T) {
	boom := errors.New("boom")
	s := Stack{Name: "p", run: func(context.Context, string, io.Reader, io.Writer, io.Writer, ...string) error { return boom }}
	if err := s.Compose(context.Background(), nil, &bytes.Buffer{}, io.Discard, "ps"); !errors.Is(err, boom) {
		t.Errorf("err = %v, want %v", err, boom)
	}
}

func TestNetworkIsTheProjectsDefaultComposeNetwork(t *testing.T) {
	s := Stack{Name: "devstack-api-abc123"}
	if got := s.Network(); got != "devstack-api-abc123_default" {
		t.Errorf("Network = %q", got)
	}
}
