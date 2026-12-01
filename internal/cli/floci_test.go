package cli

import (
	"context"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/stack"
)

var flociSvcs = []catalog.Service{catalog.Floci("aws", nil, false), {Name: "redis"}}

func TestChecklistOffersTheCloudsAsRadioRowsWithAWSPicked(t *testing.T) {
	var out strings.Builder
	runChecklist(&keyReader{keys: []string{" ", "\r"}}, &out, flociSvcs, 120, nil)
	rows := strings.Split(lastFrame(out.String()), "\r\n")
	want := []string{"(x) AWS", "( ) GCP", "( ) Azure", "[ ] run two regions"}
	for i, w := range want {
		if !strings.Contains(rows[i+1], w) || !strings.HasPrefix(rows[i+1], "      ") {
			t.Errorf("row %d = %q, want an indented %q", i+1, rows[i+1], w)
		}
	}
}

func TestChecklistReturnsTheCloudAndRegionsPicked(t *testing.T) {
	keys := []string{" ", arrowDown, arrowDown, " ", arrowDown, arrowDown, " ", "\r"} // floci, GCP, run two regions
	names, subs, err := runChecklist(&keyReader{keys: keys}, io.Discard, flociSvcs, 120, nil)
	if err != nil || !reflect.DeepEqual(names, []string{"floci"}) {
		t.Fatalf("names = %v, %v", names, err)
	}
	want := map[string][]string{"cloud:gcp": {"floci"}, "multi_region": {"floci"}}
	if !reflect.DeepEqual(subs, want) {
		t.Errorf("subs = %v, want %v", subs, want)
	}
}

func TestChecklistRadioRowCannotBeUnticked(t *testing.T) {
	keys := []string{" ", arrowDown, " ", " ", "\r"} // floci, AWS twice
	_, subs, _ := runChecklist(&keyReader{keys: keys}, io.Discard, flociSvcs, 120, nil)
	if !reflect.DeepEqual(subs, map[string][]string{"cloud:aws": {"floci"}}) {
		t.Errorf("subs = %v", subs)
	}
}

func TestUpStartsFlociForTheCloudAndRegionsPickedInTheChecklist(t *testing.T) {
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		return []string{"floci"}, map[string][]string{"cloud:azure": {"floci"}, "multi_region": {"floci"}}, nil
	}
	code, out, errOut := run("up")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	sp := call.specs[0]
	if sp.Service.Cloud != "azure" || !sp.MultiRegion || len(sp.Containers()) != 3 {
		t.Errorf("spec = cloud %s, multi %v", sp.Service.Cloud, sp.MultiRegion)
	}
	if want := "Endpoint (westeurope): http://westeurope.floci." + label(t) + ".localhost"; !strings.Contains(out, want) {
		t.Errorf("output lacks %q:\n%s", want, out)
	}
}

func TestUpStartsFlociInOneRegionForAWSWhenNoSubOptionIsPicked(t *testing.T) {
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		return []string{"floci"}, nil, nil
	}
	if code, _, errOut := run("up"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if sp := call.specs[0]; sp.Service.Cloud != "aws" || sp.MultiRegion {
		t.Errorf("spec = cloud %s, multi %v", sp.Service.Cloud, sp.MultiRegion)
	}
}

func TestEnvPrintsFlociAsItWasStartedNotAsTheConfigSays(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("floci-us-central1"), healthy("floci-europe-west1"))
	writeConfig(t, dir, "services:\n  floci:\n")
	withRecorded(t, map[string]stack.Settings{"floci": {
		Version: "0.12.0", Cloud: "gcp", Regions: []string{"us-central1", "europe-west1"}, MultiRegion: true,
		Credentials: map[string]string{"project_id": "mine"},
	}})
	_, out, errOut := run("env")
	host := "us-central1.floci." + label(t) + ".localhost"
	for _, want := range []string{"PUBSUB_EMULATOR_HOST=" + host + ":80", "GOOGLE_CLOUD_PROJECT=mine", "FLOCI_ENDPOINT_EUROPE_WEST1=http://europe-west1.floci."} {
		if !strings.Contains(out, want) {
			t.Errorf("env lacks %q:\n%s%s", want, out, errOut)
		}
	}
}

func TestStatusShowsFlociOnceForBothRegionContainers(t *testing.T) {
	inProjectWithContainers(t, healthy("floci-us-east-1"), stack.Container{Service: "floci-eu-west-1", State: "running", Health: "starting"})
	withRecorded(t, map[string]stack.Settings{"floci": {Version: "2.4.0", Cloud: "aws", Regions: []string{"us-east-1", "eu-west-1"}, MultiRegion: true}})
	_, out, _ := run("status")
	if strings.Count(out, "floci (") != 1 || !strings.Contains(out, "floci (starting)") || !strings.Contains(out, "Endpoint (eu-west-1)") {
		t.Errorf("out = %q", out)
	}
}

func TestLogsFollowsEveryFlociRegionContainer(t *testing.T) {
	inProjectWithContainers(t, healthy("floci-us-east-1"), healthy("floci-eu-west-1"), healthy("redis"))
	var got []string
	followLogs = func(_ context.Context, _ string, _ io.Writer, services ...string) error { got = services; return nil }
	if code, _, errOut := run("logs", "floci"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if !reflect.DeepEqual(got, []string{"floci-us-east-1", "floci-eu-west-1"}) {
		t.Errorf("followed %v", got)
	}
}

func TestEnvLineQuotesValuesWithSemicolons(t *testing.T) {
	if got := envLine("K", "a=1;b=2"); got != "K='a=1;b=2'" {
		t.Errorf("got %q", got)
	}
}

func TestConfigCreateRecordsFlociCloudAndRegions(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("floci-northeurope"), healthy("floci-westus2"))
	withRecorded(t, map[string]stack.Settings{"floci": {
		Version: "0.16.0", Cloud: "azure", Regions: []string{"northeurope", "westus2"}, MultiRegion: true,
	}})
	if code, _, errOut := run("config", "create"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	want := "services:\n  floci:\n    cloud: azure\n    multi_region: true\n    regions:\n      - northeurope\n      - westus2\n"
	if got := readConfig(t, dir); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
