package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
)

func resolved(t *testing.T, name string, ports map[string]int) config.Resolved {
	t.Helper()
	for _, s := range catalog.All() {
		if s.Name == name {
			r := config.Resolved{Service: s, Version: s.Version, Values: s.Defaults()}
			for k, v := range ports {
				r.Values.Port[k] = v
			}
			return r
		}
	}
	t.Fatalf("no catalog service %q", name)
	return config.Resolved{}
}

func busy(ports ...int) func(int) bool {
	return func(p int) bool {
		for _, b := range ports {
			if p == b {
				return true
			}
		}
		return false
	}
}

func TestPortConflictsNamesThePortTheServiceAndHowToOverrideIt(t *testing.T) {
	err := portConflicts([]config.Resolved{resolved(t, "postgres", nil)}, nil, busy(5432))
	if err == nil {
		t.Fatal("want an error for a port in use")
	}
	for _, want := range []string{"5432", "postgres", "devstack.yaml", "ports"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q is missing %q", err, want)
		}
	}
}

func TestPortConflictsPassesWhenAllPortsAreFree(t *testing.T) {
	if err := portConflicts([]config.Resolved{resolved(t, "rabbitmq", nil)}, nil, busy()); err != nil {
		t.Error(err)
	}
}

func TestPortConflictsListsEveryBusyPort(t *testing.T) {
	err := portConflicts([]config.Resolved{resolved(t, "rabbitmq", nil), resolved(t, "redis", nil)}, nil, busy(5672, 6379))
	if err == nil || !strings.Contains(err.Error(), "5672") || !strings.Contains(err.Error(), "6379") {
		t.Errorf("error = %v, want both busy ports", err)
	}
}

func TestPortConflictsIgnoresPortsOfContainersAlreadyRunningInTheProject(t *testing.T) {
	err := portConflicts([]config.Resolved{resolved(t, "postgres", nil)}, map[string]bool{"postgres": true}, busy(5432))
	if err != nil {
		t.Errorf("our own running container's port reported as a conflict: %v", err)
	}
}

func TestPortConflictsRejectsTheSameHostPortOnTwoServices(t *testing.T) {
	specs := []config.Resolved{resolved(t, "postgres", map[string]int{"postgres": 7000}), resolved(t, "redis", map[string]int{"redis": 7000})}
	err := portConflicts(specs, nil, busy())
	if err == nil || !strings.Contains(err.Error(), "7000") || !strings.Contains(err.Error(), "postgres") || !strings.Contains(err.Error(), "redis") {
		t.Errorf("error = %v, want port 7000 and both services named", err)
	}
}

func TestPortConflictsRejectsTheSameHostPortTwiceWithinOneService(t *testing.T) {
	sp := resolved(t, "postgres", map[string]int{"reader": 5432})
	sp.Replica = true
	err := portConflicts([]config.Resolved{sp}, nil, busy())
	if err == nil || !strings.Contains(err.Error(), "5432") {
		t.Errorf("error = %v, want duplicate port 5432 reported", err)
	}
}

// fakeDocker answers `compose ps` from the given container snapshots (the
// last one repeats) and records every call; `compose up` returns upErr.
type fakeDocker struct {
	mu        sync.Mutex
	snapshots [][]Container
	upErr     error
	calls     [][]string
	upStdin   string
	polls     int
	// pullErr is returned by `compose pull`; pullTimed records whether its
	// context carried a deadline.
	pullErr   error
	pullTimed bool
	// models: `ollama show` succeeds for names in present; `ollama pull`
	// fails with the message in pullFails[name]. execTimed records whether
	// an exec context carried a deadline; onPull runs inside every pull.
	present   map[string]bool
	pullFails map[string]string
	execTimed bool
	onPull    func()
	// runErr is returned by `docker run`, the host Ollama reachability check.
	runErr error
	// runOut is written to stdout by `docker run`; runBlocks makes it wait
	// for the context and then fail as a killed process does.
	runOut    string
	runBlocks bool
	// localImages are the image references `docker image inspect` finds;
	// buildErr is returned by `docker build`, buildTimed records whether its
	// context carried a deadline and buildStdin the Dockerfile it was given.
	localImages map[string]bool
	buildErr    error
	buildTimed  bool
	buildStdin  string
}

func (f *fakeDocker) run(ctx context.Context, _ string, stdin io.Reader, stdout, _ io.Writer, args ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, args)
	switch {
	case args[0] == "image":
		if !f.localImages[args[len(args)-1]] {
			return errors.New("exit status 1")
		}
		return nil
	case args[0] == "build":
		_, f.buildTimed = ctx.Deadline()
		b, _ := io.ReadAll(stdin)
		f.buildStdin = string(b)
		return f.buildErr
	case args[0] == "run":
		fmt.Fprint(stdout, f.runOut)
		if f.runBlocks {
			<-ctx.Done()
			return exec.Command("sh", "-c", "kill -9 $$").Run()
		}
		return f.runErr
	case slices.Contains(args, "exec"):
		model, verb := args[len(args)-1], args[len(args)-2]
		if _, timed := ctx.Deadline(); timed {
			f.execTimed = true
		}
		switch {
		case verb == "show" && !f.present[model]:
			return errors.New("exit status 1")
		case verb == "pull":
			if f.onPull != nil {
				f.onPull()
			}
			if msg, bad := f.pullFails[model]; bad {
				fmt.Fprintf(stdout, "%s\n", msg)
				return errors.New("exit status 1")
			}
		}
		return ctx.Err()
	case slices.Contains(args, "pull"):
		_, f.pullTimed = ctx.Deadline()
		return f.pullErr
	case slices.Contains(args, "ps"):
		if err := ctx.Err(); err != nil {
			return err
		}
		snap := f.snapshots[min(f.polls, len(f.snapshots)-1)]
		f.polls++
		for _, c := range snap {
			b, _ := json.Marshal(c)
			fmt.Fprintf(stdout, "%s\n", b)
		}
	case slices.Contains(args, "up"):
		b, _ := io.ReadAll(stdin)
		f.upStdin = string(b)
		return f.upErr
	}
	return nil
}

func (f *fakeDocker) upCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if slices.Contains(c, "up") {
			n++
		}
	}
	return n
}

func up(t *testing.T, f *fakeDocker, timeout time.Duration, specs ...config.Resolved) (progress string, err error) {
	t.Helper()
	return upWithBusy(t, f, timeout, busy(), specs...)
}

func upWithBusy(t *testing.T, f *fakeDocker, timeout time.Duration, inUse func(int) bool, specs ...config.Resolved) (progress string, err error) {
	t.Helper()
	oldPoll, oldBusy := pollInterval, portInUse
	pollInterval, portInUse = time.Millisecond, inUse
	t.Cleanup(func() { pollInterval, portInUse = oldPoll, oldBusy })
	var out bytes.Buffer
	err = Stack{Name: "p", run: f.run}.Up(context.Background(), specs, timeout, &out)
	return out.String(), err
}

func healthy(names ...string) []Container {
	var cs []Container
	for _, n := range names {
		cs = append(cs, Container{Service: n, State: "running", Health: "healthy"})
	}
	return cs
}

func TestUpFailsBeforeStartingAnythingWhenAPortIsInUse(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{nil}}
	_, err := upWithBusy(t, f, time.Second, busy(5432), resolved(t, "postgres", nil))
	if err == nil || !strings.Contains(err.Error(), "5432") {
		t.Errorf("error = %v, want the busy port named", err)
	}
	if f.upCalls() != 0 {
		t.Errorf("compose up ran %d times despite the port conflict", f.upCalls())
	}
}

func TestUpStartsOnlyTheNamedServicesWithoutRecreatingRunningOnes(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("postgres")}}
	if _, err := up(t, f, time.Second, resolved(t, "postgres", nil)); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range f.calls {
		if slices.Contains(c, "up") {
			got = c
		}
	}
	if want := []string{"up", "--detach", "--no-recreate"}; !slices.Equal(got[len(got)-3:], want) {
		t.Errorf("args = %v, want suffix %v", got, want)
	}
	if !strings.Contains(f.upStdin, `"postgres"`) || strings.Contains(f.upStdin, `"redis"`) {
		t.Errorf("definition must hold exactly the named services:\n%s", f.upStdin)
	}
}

func TestUpReportsProgressAndSucceedsOnceTheServiceIsHealthy(t *testing.T) {
	starting := []Container{{Service: "postgres", State: "running", Health: "starting"}}
	f := &fakeDocker{snapshots: [][]Container{starting, starting, healthy("postgres")}}
	progress, err := up(t, f, time.Second, resolved(t, "postgres", nil))
	if err != nil {
		t.Fatal(err)
	}
	if f.polls < 3 {
		t.Errorf("returned after %d polls, before the service was healthy", f.polls)
	}
	if !strings.Contains(progress, "postgres: starting") || !strings.Contains(progress, "postgres: healthy") {
		t.Errorf("progress = %q, want starting then healthy lines", progress)
	}
}

func TestUpFailsNamingTheUnhealthyServiceAndWhereToLookWhenTheTimeoutPasses(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{
		{{Service: "postgres", State: "running", Health: "starting"}, {Service: "redis", State: "running", Health: "healthy"}},
	}}
	_, err := up(t, f, 30*time.Millisecond, resolved(t, "postgres", nil), resolved(t, "redis", nil))
	if err == nil {
		t.Fatal("want a timeout error")
	}
	for _, want := range []string{"postgres", "devstack logs <service>", "memory"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q is missing %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "redis") {
		t.Errorf("error %q names a healthy service", err)
	}
}

func TestUpTreatsAMultiContainerServiceAsHealthyOnlyWhenEveryContainerIs(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{{
		{Service: "elasticsearch", State: "running", Health: "healthy"},
		{Service: "logstash", State: "running", Health: "healthy"},
		{Service: "kibana", State: "running", Health: "starting"},
	}}}
	_, err := up(t, f, 30*time.Millisecond, resolved(t, "elk", nil))
	if err == nil || !strings.Contains(err.Error(), "elk") {
		t.Errorf("error = %v, want elk reported not healthy", err)
	}
}

func TestUpFailsNamingTheServiceWhenComposeUpFails(t *testing.T) {
	f := &fakeDocker{upErr: errors.New("exit status 1"), snapshots: [][]Container{
		{{Service: "postgres", State: "running", Health: "starting"}},
	}}
	_, err := up(t, f, time.Second, resolved(t, "postgres", nil))
	if err == nil || !strings.Contains(err.Error(), "postgres") || !strings.Contains(err.Error(), "exit status 1") {
		t.Errorf("error = %v, want postgres and the compose error", err)
	}
}

func TestUpFailsEarlyWhenAContainerReportsUnhealthy(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{
		{{Service: "postgres", State: "running", Health: "unhealthy"}},
	}}
	start := time.Now()
	_, err := up(t, f, time.Minute, resolved(t, "postgres", nil))
	if err == nil || !strings.Contains(err.Error(), "postgres") || time.Since(start) > 5*time.Second {
		t.Errorf("error = %v after %v, want an immediate failure naming postgres", err, time.Since(start))
	}
}

func TestUpDoesNotReportAHealthyServiceAsStartingAgainWhenTheTimeoutPasses(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{
		{{Service: "postgres", State: "running", Health: "starting"}, {Service: "redis", State: "running", Health: "healthy"}},
	}}
	progress, _ := up(t, f, 30*time.Millisecond, resolved(t, "postgres", nil), resolved(t, "redis", nil))
	if strings.Contains(progress, "redis: starting") {
		t.Errorf("redis went back to starting after being healthy:\n%s", progress)
	}
}

func TestUpPullsMissingImagesBeforeStartingWithoutTheHealthTimeout(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("postgres")}}
	if _, err := up(t, f, time.Second, resolved(t, "postgres", nil)); err != nil {
		t.Fatal(err)
	}
	pull, start := -1, -1
	for i, c := range f.calls {
		switch {
		case slices.Contains(c, "pull") && slices.Contains(c, "missing"):
			pull = i
		case slices.Contains(c, "up"):
			start = i
		}
	}
	if pull < 0 || pull > start {
		t.Errorf("pull at call %d, up at %d, want pull first (calls: %v)", pull, start, f.calls)
	}
	if f.pullTimed {
		t.Error("image pull ran under the health timeout")
	}
}

func TestUpFailsWithoutStartingWhenPullingImagesFails(t *testing.T) {
	f := &fakeDocker{pullErr: errors.New("exit status 1"), snapshots: [][]Container{nil}}
	_, err := up(t, f, time.Second, resolved(t, "postgres", nil))
	if err == nil || !strings.Contains(err.Error(), "pull") || f.upCalls() != 0 {
		t.Errorf("error = %v, up calls = %d, want a pull error and no start", err, f.upCalls())
	}
}

func execCalls(f *fakeDocker) (calls []string) {
	for _, c := range f.calls {
		if i := slices.Index(c, "exec"); i >= 0 {
			calls = append(calls, strings.Join(c[i:], " "))
		}
	}
	return calls
}

func ollamaWithModels(t *testing.T, models ...string) config.Resolved {
	r := resolved(t, "ollama", nil)
	r.Values.Models = models
	return r
}

func TestUpPullsMissingModelsInListOrderAfterTheServerIsHealthy(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("ollama")}}
	progress, err := up(t, f, time.Second, ollamaWithModels(t, "b", "a"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"exec -T ollama ollama show b", "exec -T ollama ollama pull b", "exec -T ollama ollama show a", "exec -T ollama ollama pull a"}
	if got := execCalls(f); !slices.Equal(got, want) {
		t.Errorf("exec calls = %q, want %q", got, want)
	}
	if f.polls == 0 {
		t.Error("models were pulled before the server was polled for health")
	}
	for _, line := range []string{"ollama: pulling b\n", "ollama: b pulled", "ollama: pulling a\n", "ollama: a pulled"} {
		if !strings.Contains(progress, line) {
			t.Errorf("progress %q is missing %q", progress, line)
		}
	}
}

func TestUpSkipsModelsAlreadyDownloadedAndReportsThemReady(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("ollama")}, present: map[string]bool{"a": true}}
	progress, err := up(t, f, time.Second, ollamaWithModels(t, "a"))
	if err != nil {
		t.Fatal(err)
	}
	if got := execCalls(f); !slices.Equal(got, []string{"exec -T ollama ollama show a"}) {
		t.Errorf("exec calls = %q, want only the presence check", got)
	}
	if !strings.Contains(progress, "ollama: a ready") {
		t.Errorf("progress = %q, want a ready line", progress)
	}
}

func TestUpFailsNamingTheModelAndReasonWhenAPullFailsAndStopsPullingTheRest(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("ollama")}, pullFails: map[string]string{"nope": "Error: pull model manifest: file does not exist"}}
	_, err := up(t, f, time.Second, ollamaWithModels(t, "nope", "after"))
	if err == nil || !strings.Contains(err.Error(), `"nope"`) || !strings.Contains(err.Error(), "file does not exist") {
		t.Fatalf("error = %v, want the model and the reason", err)
	}
	for _, c := range execCalls(f) {
		if strings.HasSuffix(c, " after") {
			t.Errorf("kept going after the failed pull: %q", c)
		}
	}
}

func TestLastLine(t *testing.T) {
	boom := errors.New("exit status 1")
	tests := map[string]struct{ out, want string }{
		"carriage-return progress frames ending in an error": {"pulling 10%\rpulling 90%\rError: pull model manifest: file does not exist\n", "Error: pull model manifest: file does not exist"},
		"trailing blank lines":                               {"first\nError: boom\n\n", "Error: boom"},
		"empty output falls back to the exit error":          {"", "exit status 1"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := lastLine(tt.out, boom); got != tt.want {
				t.Errorf("lastLine = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestUpStreamsOllamaProgressOnlyToATerminal(t *testing.T) {
	for _, terminal := range []bool{true, false} {
		old := isTerminal
		isTerminal = func(io.Writer) bool { return terminal }
		f := &fakeDocker{snapshots: [][]Container{healthy("ollama")}, pullFails: map[string]string{"a": "pulling 90%\rError: boom"}}
		progress, err := up(t, f, time.Second, ollamaWithModels(t, "a"))
		isTerminal = old
		if got := strings.Contains(progress, "pulling 90%"); got != terminal {
			t.Errorf("terminal=%v: progress shows ollama output = %v:\n%s", terminal, got, progress)
		}
		if err == nil || !strings.HasSuffix(strings.SplitN(err.Error(), " (the ", 2)[0], "Error: boom") {
			t.Errorf("terminal=%v: error = %v, want ollama's last line", terminal, err)
		}
	}
}

func TestUpPullsModelsOutsideTheHealthTimeout(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("ollama")}}
	if _, err := up(t, f, time.Second, ollamaWithModels(t, "a")); err != nil {
		t.Fatal(err)
	}
	if f.execTimed {
		t.Error("model commands ran under the --timeout deadline")
	}
}

func TestUpPullsNoModelsForServicesWithoutAModelList(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("postgres")}}
	if _, err := up(t, f, time.Second, resolved(t, "postgres", nil)); err != nil {
		t.Fatal(err)
	}
	if got := execCalls(f); len(got) != 0 {
		t.Errorf("exec calls = %q, want none", got)
	}
}

func TestUpReturnsTheCancellationWhenInterruptedDuringAPull(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	f := &fakeDocker{snapshots: [][]Container{healthy("ollama")}, onPull: cancel}
	oldPoll, oldBusy := pollInterval, portInUse
	pollInterval, portInUse = time.Millisecond, busy()
	t.Cleanup(func() { pollInterval, portInUse = oldPoll, oldBusy })
	err := Stack{Name: "p", run: f.run}.Up(ctx, []config.Resolved{ollamaWithModels(t, "a")}, time.Second, &bytes.Buffer{})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}

func TestPortConflictsChecksTheReaderPortOnlyWhenReplicating(t *testing.T) {
	if err := portConflicts([]config.Resolved{resolved(t, "postgres", nil)}, nil, busy(5433)); err != nil {
		t.Errorf("single node reported the reader port: %v", err)
	}
	err := portConflicts([]config.Resolved{replicating(t, "postgres")}, nil, busy(5433))
	if err == nil || !strings.Contains(err.Error(), "5433") || !strings.Contains(err.Error(), "reader") {
		t.Errorf("error = %v, want the reader port 5433 and its key named", err)
	}
}

func TestUpWaitsForTheReaderAsWellAsTheWriter(t *testing.T) {
	writer := Container{Service: "postgres", State: "running", Health: "healthy"}
	f := &fakeDocker{snapshots: [][]Container{
		{writer, {Service: "postgres-reader", State: "running", Health: "starting"}},
		{writer, {Service: "postgres-reader", State: "running", Health: "healthy"}},
	}}
	if _, err := up(t, f, time.Second, replicating(t, "postgres")); err != nil {
		t.Fatal(err)
	}
	if f.polls < 2 {
		t.Errorf("returned after %d polls, before the reader was healthy", f.polls)
	}
}

func TestUpNamesTheReaderWhenOnlyTheReaderIsNotHealthy(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{
		{{Service: "postgres", State: "running", Health: "healthy"}, {Service: "postgres-reader", State: "running", Health: "starting"}},
	}}
	_, err := up(t, f, 30*time.Millisecond, replicating(t, "postgres"))
	if err == nil || !strings.Contains(err.Error(), "postgres (reader)") || strings.Contains(err.Error(), "writer") {
		t.Errorf("error = %v, want postgres (reader) only", err)
	}
}

func TestUpNamesOnlyTheWriterWhenTheWriterIsSlowAndTheReaderWaitsForIt(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{
		{{Service: "postgres", State: "running", Health: "starting"}, {Service: "postgres-reader", State: "created"}},
	}}
	_, err := up(t, f, 30*time.Millisecond, replicating(t, "postgres"))
	if err == nil || !strings.Contains(err.Error(), "postgres (writer)") || strings.Contains(err.Error(), "reader") {
		t.Errorf("error = %v, want postgres (writer) only", err)
	}
}

func TestUpNamesTheWriterWhenTheWriterIsUnhealthy(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{
		{{Service: "postgres", State: "running", Health: "unhealthy"}},
	}}
	_, err := up(t, f, time.Minute, replicating(t, "postgres"))
	if err == nil || !strings.Contains(err.Error(), "postgres (writer)") {
		t.Errorf("error = %v, want postgres (writer)", err)
	}
}

// hostOllamaSpec is ollama on the host, whose API listens on port.
func hostOllamaSpec(t *testing.T, port int, models ...string) config.Resolved {
	r := ollamaWithModels(t, models...)
	r.Host, r.Values.Port["api"] = true, port
	return r
}

// composeCalls counts the compose calls that change anything (not `ps`).
func composeCalls(f *fakeDocker) (n int) {
	for _, c := range f.calls {
		if c[0] == "compose" && !slices.Contains(c, "ps") {
			n++
		}
	}
	return n
}

// reachCheck is the `docker run` call that checks the host Ollama from a container.
func reachCheck(f *fakeDocker) string {
	for _, c := range f.calls {
		if c[0] == "run" {
			return strings.Join(c, " ")
		}
	}
	return ""
}

func TestUpWithHostOllamaStartsNoContainerAndPullsModelsIntoTheHost(t *testing.T) {
	api := &fakeOllama{pullLines: []string{`{"status":"success"}`}}
	f := &fakeDocker{snapshots: [][]Container{nil}}
	progress, err := up(t, f, time.Second, hostOllamaSpec(t, serveOllama(t, api), "m"))
	if err != nil {
		t.Fatal(err)
	}
	if n := composeCalls(f); n != 0 {
		t.Errorf("%d compose calls, want none for a host-only stack: %v", n, f.calls)
	}
	if want := []string{"m"}; !slices.Equal(api.pulled, want) {
		t.Errorf("host Ollama pulled %v, want %v", api.pulled, want)
	}
	for _, line := range []string{"ollama: pulling m\n", "ollama: m pulled"} {
		if !strings.Contains(progress, line) {
			t.Errorf("progress %q is missing %q", progress, line)
		}
	}
}

func TestUpWithHostOllamaChecksReachabilityFromAContainerWithTheHostGatewayMapping(t *testing.T) {
	port := serveOllama(t, &fakeOllama{})
	f := &fakeDocker{snapshots: [][]Container{nil}}
	if _, err := up(t, f, time.Second, hostOllamaSpec(t, port)); err != nil {
		t.Fatal(err)
	}
	got := reachCheck(f)
	for _, want := range []string{"run --rm", "--add-host host.docker.internal:host-gateway", fmt.Sprintf("http://host.docker.internal:%d", port)} {
		if !strings.Contains(got, want) {
			t.Errorf("docker call %q is missing %q", got, want)
		}
	}
}

func TestUpWithHostOllamaSkipsModelsTheHostAlreadyHasAndReportsThemReady(t *testing.T) {
	api := &fakeOllama{present: map[string]bool{"m": true}}
	progress, err := up(t, &fakeDocker{snapshots: [][]Container{nil}}, time.Second, hostOllamaSpec(t, serveOllama(t, api), "m"))
	if err != nil || len(api.pulled) != 0 || !strings.Contains(progress, "ollama: m ready") {
		t.Errorf("err=%v pulled=%v progress=%q; want m ready and not pulled", err, api.pulled, progress)
	}
}

func TestUpWithHostOllamaFailsNamingTheModelAndOllamasMessageWhenAPullFails(t *testing.T) {
	api := &fakeOllama{pullLines: []string{`{"error":"pull model manifest: file does not exist"}`}}
	_, err := up(t, &fakeDocker{snapshots: [][]Container{nil}}, time.Second, hostOllamaSpec(t, serveOllama(t, api), "nope", "other"))
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{`"nope"`, "file does not exist", "host Ollama keeps running"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q is missing %q", err, want)
		}
	}
	if len(api.pulled) != 1 {
		t.Errorf("pulled %v, want the run to stop at the first failure", api.pulled)
	}
}

func TestUpWithHostOllamaFailsWithAHintToStartOllamaWhenTheHostAPIDoesNotAnswer(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	u, _ := url.Parse(srv.URL)
	srv.Close()
	port, _ := strconv.Atoi(u.Port())
	f := &fakeDocker{snapshots: [][]Container{nil}}
	_, err := up(t, f, time.Second, hostOllamaSpec(t, port))
	if err == nil || !strings.Contains(err.Error(), "start Ollama on the host") || !strings.Contains(err.Error(), u.Port()) {
		t.Fatalf("err = %v, want a hint to start Ollama naming port %s", err, u.Port())
	}
	if got := reachCheck(f); got != "" {
		t.Errorf("container check ran before the host API check passed: %s", got)
	}
}

func TestUpWithHostOllamaFailsWithTheOllamaHostHintWhenAContainerCannotReachIt(t *testing.T) {
	api := &fakeOllama{pullLines: []string{`{"status":"success"}`}}
	f := &fakeDocker{snapshots: [][]Container{nil}, runErr: exec.Command("sh", "-c", "exit 1").Run()}
	_, err := up(t, f, time.Second, hostOllamaSpec(t, serveOllama(t, api), "m"))
	if err == nil || !strings.Contains(err.Error(), "OLLAMA_HOST=0.0.0.0") || !strings.Contains(err.Error(), "host.docker.internal") {
		t.Fatalf("err = %v, want the OLLAMA_HOST=0.0.0.0 hint", err)
	}
	if len(api.pulled) != 0 {
		t.Errorf("models were pulled after the container check failed: %v", api.pulled)
	}
}

func TestUpWithHostOllamaFailsWithDockerOutputAndNoOllamaHostHintWhenTheCheckContainerCannotRun(t *testing.T) {
	exit125 := exec.Command("sh", "-c", "exit 125").Run()
	cause := "docker: Error response from daemon: manifest for busybox:1.37 not found: manifest unknown."
	f := &fakeDocker{snapshots: [][]Container{nil}, runErr: exit125,
		runOut: "Unable to find image 'busybox:1.37' locally\n" + cause + "\n\nRun 'docker run --help' for more information\n"}
	_, err := up(t, f, time.Second, hostOllamaSpec(t, serveOllama(t, &fakeOllama{})))
	if err == nil || strings.Contains(err.Error(), "OLLAMA_HOST=0.0.0.0") || !strings.Contains(err.Error(), "cannot run") || !strings.Contains(err.Error(), "manifest unknown") {
		t.Fatalf("err = %v, want the docker cause without the OLLAMA_HOST hint", err)
	}
	if strings.Contains(err.Error(), "docker run --help") {
		t.Errorf("err = %v, shows docker's help trailer instead of the cause", err)
	}
}

func TestUpWithHostOllamaFailsWithATimeoutAndNoOllamaHostHintWhenTheCheckContainerIsKilledByTheDeadline(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{nil}, runBlocks: true}
	_, err := up(t, f, 50*time.Millisecond, hostOllamaSpec(t, serveOllama(t, &fakeOllama{})))
	if err == nil || strings.Contains(err.Error(), "OLLAMA_HOST=0.0.0.0") || !strings.Contains(err.Error(), "did not finish within 50ms") {
		t.Fatalf("err = %v, want a timeout error without the OLLAMA_HOST hint", err)
	}
}

func TestUpWithHostOllamaFailsAskingForDownWhenAnOllamaContainerAlreadyExists(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{{{Service: "ollama", State: "running"}}}}
	api := &fakeOllama{pullLines: []string{`{"status":"success"}`}}
	_, err := up(t, f, time.Second, hostOllamaSpec(t, serveOllama(t, api), "m"))
	if err == nil || !strings.Contains(err.Error(), "devstack down") {
		t.Fatalf("err = %v, want a request to run devstack down first", err)
	}
	if len(api.pulled) != 0 || reachCheck(f) != "" {
		t.Errorf("host Ollama was used despite the leftover container: pulled=%v", api.pulled)
	}
}

func TestUpWithHostOllamaAndOtherServicesDoesNotReportOllamaHealthy(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("postgres")}}
	progress, err := up(t, f, time.Second, resolved(t, "postgres", nil), hostOllamaSpec(t, serveOllama(t, &fakeOllama{})))
	if err != nil || strings.Contains(progress, "ollama: healthy") {
		t.Errorf("err=%v progress=%q, want no healthy line for the host Ollama", err, progress)
	}
}

func TestUpWithHostOllamaAndOtherServicesLeavesOllamaOutOfTheComposeFile(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("postgres")}}
	_, err := up(t, f, time.Second, resolved(t, "postgres", nil), hostOllamaSpec(t, serveOllama(t, &fakeOllama{})))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.upStdin, "ollama") {
		t.Errorf("compose file runs an ollama container: %s", f.upStdin)
	}
}

func TestUpWithHostOllamaDoesNotCheckThatItsAPIPortIsFree(t *testing.T) {
	port := serveOllama(t, &fakeOllama{})
	_, err := upWithBusy(t, &fakeDocker{snapshots: [][]Container{nil}}, time.Second, busy(port), hostOllamaSpec(t, port))
	if err != nil {
		t.Errorf("the host Ollama's own port was reported as a conflict: %v", err)
	}
}

func TestAOneShotCountsAsHealthyOnceItExitedCleanly(t *testing.T) {
	sp := spec(t, "keycloak")
	sp.Database = "postgres"
	running := Container{Service: "keycloak", State: "running", Health: "healthy"}
	cases := []struct {
		setup Container
		want  string
	}{
		{Container{Service: "keycloak-db", State: "running"}, "starting"},
		{Container{Service: "keycloak-db", State: "exited", ExitCode: 0}, "healthy"},
		{Container{Service: "keycloak-db", State: "exited", ExitCode: 1}, "unhealthy"},
	}
	for _, c := range cases {
		if got := serviceStates([]config.Resolved{sp}, []Container{running, c.setup}, true)["keycloak"]; got != c.want {
			t.Errorf("setup %+v: state %q, want %q", c.setup, got, c.want)
		}
	}
}

// builtRedis is redis with its image built locally from the official one.
func builtRedis(t *testing.T) config.Resolved {
	t.Helper()
	sp := resolved(t, "redis", nil)
	cs := slices.Clone(sp.Service.Containers)
	cs[0].Image = "devstack/redis"
	cs[0].Build = &catalog.Build{From: "redis", Steps: []string{"RUN echo extra"}}
	sp.Service.Containers = cs
	return sp
}

func (f *fakeDocker) callsWith(verb string) (n int) {
	for _, c := range f.calls {
		if c[0] == verb {
			n++
		}
	}
	return n
}

func TestUpBuildsALocallyBuiltImageThatIsMissingFromTheOfficialBase(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("redis")}}
	sp := builtRedis(t)
	if _, err := up(t, f, time.Second, sp); err != nil {
		t.Fatal(err)
	}
	want := "FROM redis:" + sp.Version + "\nRUN echo extra\n"
	if f.callsWith("build") != 1 || f.buildStdin != want {
		t.Errorf("builds = %d, dockerfile = %q, want one build of %q", f.callsWith("build"), f.buildStdin, want)
	}
}

func TestUpTagsTheBuiltImageWithTheLocalReference(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("redis")}}
	sp := builtRedis(t)
	if _, err := up(t, f, time.Second, sp); err != nil {
		t.Fatal(err)
	}
	ref := "devstack/redis:" + sp.Version
	if !slices.ContainsFunc(f.calls, func(c []string) bool { return c[0] == "build" && slices.Contains(c, ref) }) {
		t.Errorf("no build tagged %s (calls: %v)", ref, f.calls)
	}
}

func TestUpDoesNotRebuildALocallyBuiltImageThatIsPresent(t *testing.T) {
	sp := builtRedis(t)
	f := &fakeDocker{snapshots: [][]Container{healthy("redis")}, localImages: map[string]bool{"devstack/redis:" + sp.Version: true}}
	if _, err := up(t, f, time.Second, sp); err != nil {
		t.Fatal(err)
	}
	if f.callsWith("build") != 0 {
		t.Errorf("build ran for a present image (calls: %v)", f.calls)
	}
}

func TestUpBuildsBeforeStartingWithoutTheHealthTimeout(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("redis")}}
	if _, err := up(t, f, time.Second, builtRedis(t)); err != nil {
		t.Fatal(err)
	}
	build, start := -1, -1
	for i, c := range f.calls {
		switch {
		case c[0] == "build":
			build = i
		case slices.Contains(c, "up"):
			start = i
		}
	}
	if build < 0 || build > start {
		t.Errorf("build at call %d, up at %d, want build first", build, start)
	}
	if f.buildTimed {
		t.Error("image build ran under the health timeout")
	}
}

func TestUpFailsNamingTheServiceAndReasonWithoutStartingWhenTheBuildFails(t *testing.T) {
	f := &fakeDocker{buildErr: errors.New("exit status 1"), snapshots: [][]Container{nil}}
	_, err := up(t, f, time.Second, builtRedis(t))
	if err == nil || !strings.Contains(err.Error(), "redis") || !strings.Contains(err.Error(), "build") || f.upCalls() != 0 {
		t.Errorf("error = %v, up calls = %d, want a redis build error and no start", err, f.upCalls())
	}
}

func TestUpDoesNotPullAnImageItBuildsLocally(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("redis")}}
	if _, err := up(t, f, time.Second, builtRedis(t)); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(f.calls, func(c []string) bool { return slices.Contains(c, "pull") }) {
		t.Errorf("pulled a locally built image (calls: %v)", f.calls)
	}
}
