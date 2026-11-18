package stack

import (
	"context"
	"io"
	"reflect"
	"testing"
)

func outputting(out string, c *call) runner {
	return func(_ context.Context, dir string, _ io.Reader, stdout, _ io.Writer, args ...string) error {
		c.dir, c.args = dir, args
		_, err := io.WriteString(stdout, out)
		return err
	}
}

func TestContainersParsesOneRecordPerLineOfComposePs(t *testing.T) {
	var c call
	s := Stack{Name: "p", run: outputting(
		`{"Service":"postgres","State":"running","Health":"healthy","Name":"p-postgres-1"}`+"\n"+
			`{"Service":"kibana","State":"exited","Health":"","ExitCode":1}`+"\n", &c)}
	got, err := s.Containers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []Container{{"postgres", "running", "healthy", 0}, {"kibana", "exited", "", 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestContainersAsksComposeForEveryContainerOfTheProjectIncludingStoppedOnes(t *testing.T) {
	var c call
	s := Stack{Name: "p", run: outputting("", &c)}
	if _, err := s.Containers(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"compose", "-p", "p", "ps", "-a", "--format", "json"}; !reflect.DeepEqual(c.args, want) {
		t.Errorf("args = %v, want %v", c.args, want)
	}
}

func TestContainersIsEmptyWhenTheProjectHasNone(t *testing.T) {
	var c call
	s := Stack{Name: "p", run: outputting("", &c)}
	got, err := s.Containers(context.Background())
	if err != nil || len(got) != 0 {
		t.Errorf("got %v, %v; want none", got, err)
	}
}

func TestLogsFollowsTheNamedComposeServices(t *testing.T) {
	var c call
	s := Stack{Name: "p", run: recorder(&c)}
	if err := s.Logs(context.Background(), io.Discard, io.Discard, "kibana", "redis"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"compose", "-p", "p", "logs", "--follow", "kibana", "redis"}; !reflect.DeepEqual(c.args, want) {
		t.Errorf("args = %v, want %v", c.args, want)
	}
}

func TestLogsWithNoServicesFollowsTheWholeProject(t *testing.T) {
	var c call
	s := Stack{Name: "p", run: recorder(&c)}
	if err := s.Logs(context.Background(), io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if want := []string{"compose", "-p", "p", "logs", "--follow"}; !reflect.DeepEqual(c.args, want) {
		t.Errorf("args = %v, want %v", c.args, want)
	}
}
