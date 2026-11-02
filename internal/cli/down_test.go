package cli

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/stack"
)

func withFakeDown(t *testing.T) *[]bool {
	t.Helper()
	var got []bool
	downStack = func(_ context.Context, volumes bool, _, _ io.Writer) error {
		got = append(got, volumes)
		return nil
	}
	checkDocker = func(context.Context) error { return nil }
	t.Cleanup(func() { downStack = realDown; checkDocker = stack.CheckDocker })
	return &got
}

func TestDownKeepsVolumesByDefault(t *testing.T) {
	got := withFakeDown(t)
	if code, _, errOut := run("down"); code != 0 || len(*got) != 1 || (*got)[0] {
		t.Errorf("code=%d calls=%v stderr=%q, want one call with volumes=false", code, *got, errOut)
	}
}

func TestDownVolumesFlagDeletesVolumes(t *testing.T) {
	got := withFakeDown(t)
	if code, _, errOut := run("down", "--volumes"); code != 0 || len(*got) != 1 || !(*got)[0] {
		t.Errorf("code=%d calls=%v stderr=%q, want one call with volumes=true", code, *got, errOut)
	}
}

func TestDownRejectsUnexpectedArgumentsWithoutTouchingTheStack(t *testing.T) {
	for _, args := range [][]string{{"down", "postgres"}, {"down", "-v"}} {
		got := withFakeDown(t)
		code, _, errOut := run(args...)
		if code == 0 || len(*got) != 0 || !strings.Contains(errOut, "down") {
			t.Errorf("%v: code=%d calls=%v stderr=%q", args, code, *got, errOut)
		}
	}
}

func TestDownFailsBeforeRunningWhenDockerIsUnavailable(t *testing.T) {
	got := withFakeDown(t)
	checkDocker = func(context.Context) error { return io.ErrUnexpectedEOF }
	if code, _, _ := run("down"); code == 0 || len(*got) != 0 {
		t.Errorf("code=%d calls=%v", code, *got)
	}
}
