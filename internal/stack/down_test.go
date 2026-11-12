package stack

import (
	"bytes"
	"context"
	"errors"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// downRunner records every docker call and answers `ps -aq` with psOut.
func downRunner(calls *[][]string, psOut string) runner {
	return func(_ context.Context, _ string, _ io.Reader, stdout, _ io.Writer, args ...string) error {
		*calls = append(*calls, args)
		if args[len(args)-1] == "-aq" {
			_, _ = io.WriteString(stdout, psOut)
		}
		return nil
	}
}

func TestDownRemovesTheProjectContainersButKeepsItsVolumes(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "p", run: downRunner(&calls, "abc123\n")}
	if err := s.Down(context.Background(), false, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if want := []string{"compose", "-p", "p", "down"}; !slices.ContainsFunc(calls, func(c []string) bool { return reflect.DeepEqual(c, want) }) {
		t.Errorf("calls = %v, want %v", calls, want)
	}
}

func TestDownWithVolumesAlsoDeletesTheProjectVolumes(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "p", run: downRunner(&calls, "abc123\n")}
	if err := s.Down(context.Background(), true, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if want := []string{"compose", "-p", "p", "down", "--volumes"}; !slices.ContainsFunc(calls, func(c []string) bool { return reflect.DeepEqual(c, want) }) {
		t.Errorf("calls = %v, want %v", calls, want)
	}
}

func TestDownWithVolumesStillDeletesVolumesWhenNoContainersExist(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "p", run: downRunner(&calls, "")}
	if err := s.Down(context.Background(), true, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if want := []string{"compose", "-p", "p", "down", "--volumes"}; !slices.ContainsFunc(calls, func(c []string) bool { return reflect.DeepEqual(c, want) }) {
		t.Errorf("calls = %v, want %v", calls, want)
	}
}

func TestDownSaysNothingIsRunningAndSkipsComposeDownWhenThereAreNoContainers(t *testing.T) {
	var calls [][]string
	var out bytes.Buffer
	s := Stack{Name: "p", run: downRunner(&calls, "\n")}
	if err := s.Down(context.Background(), false, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Nothing running") {
		t.Errorf("stdout = %q, want a 'Nothing running' message", out.String())
	}
	for _, c := range calls {
		if c[3] == "down" {
			t.Errorf("ran %v with nothing to stop", c)
		}
	}
}

func TestDownReportsWhatItRemovedAndWhetherDataWasKept(t *testing.T) {
	for volumes, want := range map[bool]string{false: "data kept", true: "data deleted"} {
		var calls [][]string
		var out bytes.Buffer
		s := Stack{Name: "p", run: downRunner(&calls, "abc\n")}
		if err := s.Down(context.Background(), volumes, &out, io.Discard); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), want) {
			t.Errorf("volumes=%v: stdout = %q, want %q", volumes, out.String(), want)
		}
	}
}

func TestDownReturnsTheComposeError(t *testing.T) {
	boom := errors.New("boom")
	s := Stack{Name: "p", run: func(_ context.Context, _ string, _ io.Reader, _, _ io.Writer, args ...string) error {
		if args[len(args)-1] == "-aq" {
			return nil
		}
		return boom
	}}
	// ps -aq reports containers only via stdout, so an empty list plus volumes forces the down call.
	if err := s.Down(context.Background(), true, io.Discard, io.Discard); !errors.Is(err, boom) {
		t.Errorf("err = %v, want %v", err, boom)
	}
}

func TestDownStopsBeforeDownWhenListingContainersFails(t *testing.T) {
	boom := errors.New("boom")
	s := Stack{Name: "p", run: func(context.Context, string, io.Reader, io.Writer, io.Writer, ...string) error { return boom }}
	if err := s.Down(context.Background(), false, io.Discard, io.Discard); !errors.Is(err, boom) {
		t.Errorf("err = %v, want %v", err, boom)
	}
}
