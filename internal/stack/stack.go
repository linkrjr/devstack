package stack

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// runner runs the docker CLI with args in dir.
type runner func(ctx context.Context, dir string, stdin io.Reader, stdout, stderr io.Writer, args ...string) error

func execDocker(ctx context.Context, dir string, stdin io.Reader, stdout, stderr io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = dir, stdin, stdout, stderr
	return cmd.Run()
}

// CheckDocker fails with a fix-it message when Docker is not installed or its daemon is not running.
func CheckDocker(ctx context.Context) error { return check(ctx, exec.LookPath, execDocker) }

func check(ctx context.Context, lookPath func(string) (string, error), run runner) error {
	if _, err := lookPath("docker"); err != nil {
		return errors.New("docker is not installed: install Docker Desktop, OrbStack or Colima")
	}
	// A daemon that is still booting can leave `docker info` hanging.
	probe, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := run(probe, "", nil, io.Discard, io.Discard, "info"); err != nil {
		return errors.New("docker is not running: start Docker Desktop, OrbStack or Colima")
	}
	if err := run(probe, "", nil, io.Discard, io.Discard, "compose", "version"); err != nil {
		return errors.New("docker compose is not installed: install the Docker Compose plugin (bundled with Docker Desktop and OrbStack, `brew install docker-compose` with Colima)")
	}
	return nil
}

var invalidNameChars = regexp.MustCompile(`[^a-z0-9_-]+`)

// ProjectName is the Compose project for the project folder dir: its
// sanitised name plus a short hash of its full path, so same-named folders
// in different places get separate stacks.
func ProjectName(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	// One folder, one stack, however its path is spelled.
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	base := strings.Trim(invalidNameChars.ReplaceAllString(strings.ToLower(filepath.Base(abs)), "-"), "-_")
	if base == "" {
		base = "project"
	}
	sum := sha256.Sum256([]byte(abs))
	return fmt.Sprintf("devstack-%s-%s", base, hex.EncodeToString(sum[:3]))
}

// Stack runs `docker compose` for one project.
type Stack struct {
	Name string
	// Host is the project's label in proxy hostnames (see ProxyLabel).
	Host string
	run  runner
}

// ForDir returns the stack of the project folder dir.
func ForDir(dir string) Stack {
	return Stack{Name: ProjectName(dir), Host: ProxyLabel(dir), run: execDocker}
}

// Compose runs `docker compose -p <project> args...`. A non-nil file is the
// Compose definition, piped on stdin. It runs in an empty temporary folder
// so a compose.yaml or .env in the project is never picked up.
func (s Stack) Compose(ctx context.Context, file []byte, stdout, stderr io.Writer, args ...string) error {
	dir, err := os.MkdirTemp("", "devstack-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	full := []string{"compose", "-p", s.Name}
	var stdin io.Reader
	if file != nil {
		full = append(full, "-f", "-")
		stdin = bytes.NewReader(file)
	}
	return s.run(ctx, dir, stdin, stdout, stderr, append(full, args...)...)
}

// Network is the name of the project's Compose network, which every
// container of the stack joins.
func (s Stack) Network() string { return s.Name + "_default" }
