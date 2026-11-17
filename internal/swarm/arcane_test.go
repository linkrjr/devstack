package swarm

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
	"unicode"
)

const manager1 = "devstack-swarm-manager-1"

func createWithArcane(t *testing.T, c *Cluster) (string, error) {
	t.Helper()
	var out strings.Builder
	err := c.Create(context.Background(), defaults(), &out)
	return out.String(), err
}

func noArcane() Options {
	o := defaults()
	o.NoArcane = true
	return o
}

func savedLogin(t *testing.T, c *Cluster) ArcaneLogin {
	t.Helper()
	l, ok, err := c.loadArcane()
	if err != nil || !ok {
		t.Fatalf("no saved login: ok=%v err=%v", ok, err)
	}
	return l
}

func meetsArcanePolicy(p string) bool {
	var upper, lower, digit, symbol bool
	for _, r := range p {
		switch {
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		case unicode.IsDigit(r):
			digit = true
		default:
			symbol = true
		}
	}
	return len(p) >= 12 && upper && lower && digit && symbol
}

func TestCreateRecordsTheArcaneChoiceWithTheNodeCounts(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	r, ok, _ := c.loadRecord()
	if !ok || r.Shape != (Shape{1, 2}) || !r.Arcane {
		t.Errorf("record = %+v ok=%v", r, ok)
	}
}

func TestCreateWithNoArcaneRecordsThatArcaneIsOff(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	if err := c.Create(context.Background(), noArcane(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if r, _, _ := c.loadRecord(); r.Arcane {
		t.Errorf("record = %+v", r)
	}
}

func TestLoadRecordTreatsAShapeWrittenBeforeArcaneAsNoArcane(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	if err := os.WriteFile(c.ShapePath, []byte(`{"managers":1,"workers":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	r, ok, err := c.loadRecord()
	if err != nil || !ok || r.Arcane || r.Shape != (Shape{1, 2}) {
		t.Errorf("record = %+v ok=%v err=%v", r, ok, err)
	}
}

func TestCreatePullsTheArcaneManagerImageOnTheFirstManagerAfterEveryNodeIsReady(t *testing.T) {
	lima := newSim()
	if _, err := createWithArcane(t, createCluster(t, lima, &fake{})); err != nil {
		t.Fatal(err)
	}
	pull := lima.index("shell " + manager1 + " sudo docker pull ghcr.io/getarcaneapp/manager:latest")
	lastJoin := lima.index("shell devstack-swarm-worker-2 sudo docker swarm join")
	if pull < 0 || pull < lastJoin {
		t.Errorf("pull=%d lastJoin=%d calls=%v", pull, lastJoin, lima.calls)
	}
}

func TestCreateRunsArcaneAsAPlainRestartingContainerWithTheDockerSocketADataVolumeAndPort3552(t *testing.T) {
	lima := newSim()
	if _, err := createWithArcane(t, createCluster(t, lima, &fake{})); err != nil {
		t.Fatal(err)
	}
	var run string
	for _, c := range lima.calls {
		if strings.HasPrefix(c, "shell "+manager1+" sudo docker run") {
			run = c
		}
	}
	for _, want := range []string{" -d ", "--name arcane", "--restart unless-stopped", "-p 3552:3552", "-v /var/run/docker.sock:/var/run/docker.sock", "-v arcane-data:/app/data", "ghcr.io/getarcaneapp/manager:latest"} {
		if !strings.Contains(run, want) {
			t.Errorf("docker run lacks %q: %s", want, run)
		}
	}
	if lima.called("shell " + manager1 + " sudo docker service") {
		t.Errorf("Arcane started as a service: %v", lima.calls)
	}
}

func TestCreateGivesArcaneTheSavedLoginThroughAnEnvFileOnStdin(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	l := savedLogin(t, c)
	var run string
	for _, call := range lima.calls {
		if strings.HasPrefix(call, "shell "+manager1+" sudo docker run") {
			run = call
		}
	}
	if !strings.Contains(run, "--env-file /dev/stdin") {
		t.Errorf("docker run does not read an env file from stdin: %s", run)
	}
	for _, want := range []string{
		"ARCANE_DEFAULT_ADMIN_USERNAME=arcane\n",
		"ARCANE_DEFAULT_ADMIN_PASSWORD=" + l.Password + "\n",
		"ARCANE_ADMIN_STATIC_API_KEY=" + l.APIKey + "\n",
		"ARCANE_ENCRYPTION_KEY=" + l.EncryptionKey + "\n",
	} {
		if !strings.Contains(lima.stdins[run], want) {
			t.Errorf("stdin lacks %q:\n%s", want, lima.stdins[run])
		}
	}
}

func TestCreateKeepsTheArcaneSecretsOutOfEveryLimactlAndDockerArgument(t *testing.T) {
	lima, docker := newSim(), &fake{}
	c := createCluster(t, lima, docker)
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	l := savedLogin(t, c)
	for _, call := range append(lima.calls, docker.calls...) {
		for _, secret := range []string{l.Password, l.APIKey, l.EncryptionKey} {
			if strings.Contains(call, secret) {
				t.Errorf("secret %q in argv: %s", secret, call)
			}
		}
	}
}

func TestStartArcaneUsesTheLoginItIsGivenAndLeavesTheSavedLoginAlone(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	saved := ArcaneLogin{Username: "arcane", Password: "Saved-Pass.1234", APIKey: "arc_saved", EncryptionKey: strings.Repeat("a", 32)}
	if err := c.saveArcane(saved); err != nil {
		t.Fatal(err)
	}
	if err := c.startArcane(context.Background(), saved, time.Minute, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	var run string
	for _, call := range lima.calls {
		if strings.HasPrefix(call, "shell "+manager1+" sudo docker run") {
			run = call
		}
	}
	if !strings.Contains(lima.stdins[run], "ARCANE_DEFAULT_ADMIN_PASSWORD=Saved-Pass.1234\n") {
		t.Errorf("stdin = %q", lima.stdins[run])
	}
	if got := savedLogin(t, c); got != saved {
		t.Errorf("saved login changed: %+v", got)
	}
}

func TestCreateSavesALoginWhosePasswordMeetsArcanesPolicy(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	l := savedLogin(t, c)
	if l.Username != "arcane" || !meetsArcanePolicy(l.Password) {
		t.Errorf("login = %+v", l)
	}
}

func TestCreateSavesAnEncryptionKeyOfAtLeast32CharactersAndAnArcPrefixedAPIKey(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	l := savedLogin(t, c)
	if len(l.EncryptionKey) < 32 || !strings.HasPrefix(l.APIKey, "arc_") {
		t.Errorf("login = %+v", l)
	}
}

func TestCreateGeneratesADifferentLoginForEachCluster(t *testing.T) {
	a, b := createCluster(t, newSim(), &fake{}), createCluster(t, newSim(), &fake{})
	for _, c := range []*Cluster{a, b} {
		if _, err := createWithArcane(t, c); err != nil {
			t.Fatal(err)
		}
	}
	if la, lb := savedLogin(t, a), savedLogin(t, b); la.Password == lb.Password || la.APIKey == lb.APIKey || la.EncryptionKey == lb.EncryptionKey {
		t.Errorf("same secrets: %+v %+v", la, lb)
	}
}

func TestCreateSavesTheLoginReadableOnlyByTheUser(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(c.ArcanePath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("info = %v err = %v", info, err)
	}
}

func TestCreatePrintsTheDirectURLTheUsernameAndThePassword(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	out, err := createWithArcane(t, c)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"http://127.0.0.1:3552", "arcane", savedLogin(t, c).Password} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestCreateWaitsUntilArcaneAnswersOnTheDirectURL(t *testing.T) {
	var probed []string
	c := createCluster(t, newSim(), &fake{})
	c.Probe = func(_ context.Context, url string) error {
		probed = append(probed, url)
		if len(probed) < 3 {
			return errors.New("connection refused")
		}
		return nil
	}
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	// Three probes while waiting, then one for the status at the end.
	if len(probed) != 4 || probed[0] != "http://127.0.0.1:3552" {
		t.Errorf("probed = %v", probed)
	}
}

func TestCreateFailsNamingTheNodeAndTheWaitWhenArcaneNeverAnswers(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	c.Probe = func(context.Context, string) error { return errors.New("connection refused") }
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	err := c.Create(context.Background(), o, &strings.Builder{})
	for _, want := range []string{manager1, "answer", "connection refused", "devstack swarm create"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
	if lima.called("delete") || lima.called("stop") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestCreateFailsNamingTheNodeAndThePullWhenTheImageCannotBePulled(t *testing.T) {
	lima := newSim()
	lima.failOn = "shell " + manager1 + " sudo docker pull"
	err := createCluster(t, lima, &fake{}).Create(context.Background(), defaults(), &strings.Builder{})
	for _, want := range []string{manager1, "pull", "boom", "devstack swarm create"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
	if lima.called("shell " + manager1 + " sudo docker run") {
		t.Error("started a container after the pull failed")
	}
}

func TestCreateFailsNamingTheNodeAndTheStartWhenTheContainerCannotBeStarted(t *testing.T) {
	lima := newSim()
	lima.failOn = "shell " + manager1 + " sudo docker run"
	err := createCluster(t, lima, &fake{}).Create(context.Background(), defaults(), &strings.Builder{})
	for _, want := range []string{manager1, "start", "boom", "devstack swarm create"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
}

func TestCreateLeavesTheSwarmNodesReadyWhenArcaneSetupFails(t *testing.T) {
	lima := newSim()
	lima.failOn = "shell " + manager1 + " sudo docker pull"
	c := createCluster(t, lima, &fake{})
	_ = c.Create(context.Background(), defaults(), &strings.Builder{})
	if pending, err := c.notReady(context.Background()); err != nil || len(pending) != 0 {
		t.Errorf("pending=%v err=%v", pending, err)
	}
}

func TestCreateWithNoArcaneStartsNoArcaneAndSavesNoLogin(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	c.Probe = func(context.Context, string) error { t.Error("probed Arcane"); return nil }
	var out strings.Builder
	if err := c.Create(context.Background(), noArcane(), &out); err != nil {
		t.Fatal(err)
	}
	if lima.called("shell "+manager1+" sudo docker pull") || lima.called("shell "+manager1+" sudo docker run") {
		t.Errorf("calls = %v", lima.calls)
	}
	if _, err := os.Stat(c.ArcanePath); !os.IsNotExist(err) {
		t.Errorf("login file: %v", err)
	}
	if strings.Contains(out.String(), "3552") || strings.Contains(strings.ToLower(out.String()), "arcane") {
		t.Errorf("output mentions Arcane:\n%s", out.String())
	}
}

func TestDeleteRemovesTheSavedLogin(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.ArcanePath); !os.IsNotExist(err) {
		t.Errorf("login file: %v", err)
	}
}

func TestDeleteSucceedsWhenThereIsNoSavedLogin(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	if err := c.Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Error(err)
	}
}

func TestCreateWithCountsDifferentFromTheRecordedClusterStillFailsWhenArcaneIsOn(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	o := defaults()
	o.Workers = 1
	if err := c.Create(context.Background(), o, &strings.Builder{}); err == nil || !strings.Contains(err.Error(), "devstack swarm delete") {
		t.Errorf("err = %v", err)
	}
}

func TestSaveArcaneTightensTheModeOfAnExistingWorldReadableFile(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	if err := os.WriteFile(c.ArcanePath, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.saveArcane(ArcaneLogin{Username: "arcane"}); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(c.ArcanePath); info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", info.Mode().Perm())
	}
}
