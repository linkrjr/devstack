package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func resolveFile(t *testing.T, body string, args ...string) ([]Resolved, error) {
	t.Helper()
	f, err := Load(writeConfig(t, body))
	if err != nil {
		t.Fatal(err)
	}
	return Resolve(args, f)
}

func TestResolveRunsFlociForAWSInOneRegionByDefault(t *testing.T) {
	got, err := resolveFile(t, "services:\n  floci:\n")
	if err != nil || len(got) != 1 {
		t.Fatalf("Resolve = %+v, %v", got, err)
	}
	r := got[0]
	if r.Service.Cloud != "aws" || r.MultiRegion || !reflect.DeepEqual(r.Regions, []string{"us-east-1", "eu-west-1"}) {
		t.Errorf("resolved = cloud %s, multi %v, regions %v", r.Service.Cloud, r.MultiRegion, r.Regions)
	}
	// The emulator, its dashboard and the console.
	if len(r.Containers()) != 3 || r.Version != "2.4.0" {
		t.Errorf("containers = %d, version %s", len(r.Containers()), r.Version)
	}
}

func TestResolveRunsFlociForTheConfiguredCloudInTwoRegions(t *testing.T) {
	got, err := resolveFile(t, "services:\n  floci:\n    cloud: azure\n    multi_region: true\n    regions: [northeurope, westus2]\n    credentials:\n      account_name: acct\n")
	if err != nil {
		t.Fatal(err)
	}
	r := got[0]
	if r.Service.Cloud != "azure" || !r.MultiRegion || r.Version != "0.16.0" || r.Values.Cred["account_name"] != "acct" {
		t.Errorf("resolved = %+v", r)
	}
	var names []string
	for _, c := range r.Containers() {
		names = append(names, c.Name)
	}
	if want := []string{"floci-northeurope", "floci-westus2", "floci-ui"}; !reflect.DeepEqual(names, want) {
		t.Errorf("containers = %v, want %v", names, want)
	}
}

func TestResolveKeepsTheCloudButRunsOneRegionForFlociNamedOnTheCommandLine(t *testing.T) {
	got, err := resolveFile(t, "services:\n  floci:\n    cloud: gcp\n    multi_region: true\n", "floci")
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Service.Cloud != "gcp" || got[0].MultiRegion || len(got[0].Containers()) != 2 {
		t.Errorf("resolved = cloud %s, multi %v", got[0].Service.Cloud, got[0].MultiRegion)
	}
}

func TestResolveRejectsBadFlociSettings(t *testing.T) {
	tests := map[string]struct{ body, want string }{
		"unknown cloud":       {"services:\n  floci:\n    cloud: oci\n", `unknown cloud "oci" (valid: aws, gcp, azure)`},
		"one region":          {"services:\n  floci:\n    regions: [us-east-1]\n", "exactly 2 regions"},
		"same region twice":   {"services:\n  floci:\n    regions: [us-east-1, us-east-1]\n", "two different regions"},
		"bad region name":     {"services:\n  floci:\n    regions: [US_EAST, eu-west-1]\n", `region "US_EAST"`},
		"multi not a bool":    {"services:\n  floci:\n    multi_region: maybe\n", "multi_region must be true or false"},
		"cloud on postgres":   {"services:\n  postgres:\n    cloud: aws\n", "postgres: cloud is only supported for floci"},
		"regions on redis":    {"services:\n  redis:\n    regions: [a, b]\n", "redis: regions is only supported for floci"},
		"aws credential, gcp": {"services:\n  floci:\n    cloud: gcp\n    credentials:\n      access_key_id: x\n", `unknown credential "access_key_id" (valid: project_id)`},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := resolveFile(t, tc.body)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestResolveRejectsTheRemovedHTTPPortKeys(t *testing.T) {
	_, err := resolveFile(t, "services:\n  mailpit:\n    ports:\n      ui: 9025\n")
	if err == nil || !strings.Contains(err.Error(), `unknown port "ui" (valid: smtp)`) {
		t.Fatalf("err = %v", err)
	}
}

func TestSetFlociRebuildsForTheChosenCloud(t *testing.T) {
	r := resolved(t, "floci")
	r.SetFloci("gcp", nil, true)
	if r.Service.Cloud != "gcp" || !r.MultiRegion || r.Values.Cred["project_id"] != "floci-local" || len(r.Containers()) != 3 {
		t.Errorf("resolved = %+v", r)
	}
}

func TestExposeFillsInProxyURLs(t *testing.T) {
	r := resolved(t, "mailpit")
	r.Expose("shop", 8080)
	if got := r.Values.URL["ui"]; got != "http://mailpit.shop.localhost:8080" {
		t.Errorf("URL = %q", got)
	}
}

func TestMarshalWritesOnlyTheFlociSettingsThatDifferFromTheDefaults(t *testing.T) {
	r := resolved(t, "floci")
	if got, _ := Marshal([]Resolved{r}); string(got) != "services:\n  floci:\n" {
		t.Errorf("defaults: got %q", got)
	}
	r.SetFloci("gcp", []string{"us-central1", "asia-east1"}, true)
	got, err := Marshal([]Resolved{r})
	if err != nil {
		t.Fatal(err)
	}
	want := "services:\n  floci:\n    cloud: gcp\n    multi_region: true\n    regions:\n      - us-central1\n      - asia-east1\n"
	if string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestMarshalledFlociConfigResolvesBackToTheSameSelection(t *testing.T) {
	r := resolved(t, "floci")
	r.SetFloci("azure", []string{"northeurope", "westus2"}, true)
	body, err := Marshal([]Resolved{r})
	if err != nil {
		t.Fatal(err)
	}
	got, err := resolveFile(t, string(body))
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Service.Cloud != "azure" || !got[0].MultiRegion || !reflect.DeepEqual(got[0].Regions, r.Regions) {
		t.Errorf("round trip = %+v", got[0])
	}
}

func withGlobal(t *testing.T, body string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if body != "" {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old := GlobalPath
	GlobalPath = func() (string, error) { return path, nil }
	t.Cleanup(func() { GlobalPath = old })
}

func TestLoadGlobalDefaultsTheProxyPortTo80(t *testing.T) {
	withGlobal(t, "")
	g, err := LoadGlobal()
	if err != nil || g.Proxy.Port != 80 {
		t.Fatalf("LoadGlobal = %+v, %v", g, err)
	}
}

func TestLoadGlobalReadsTheProxyPort(t *testing.T) {
	withGlobal(t, "proxy:\n  port: 8088\n")
	g, err := LoadGlobal()
	if err != nil || g.Proxy.Port != 8088 {
		t.Fatalf("LoadGlobal = %+v, %v", g, err)
	}
}

func TestLoadGlobalRejectsBadFiles(t *testing.T) {
	for _, body := range []string{"proxy:\n  port: 0\n", "proxy:\n  prot: 80\n", "proxy: [\n"} {
		withGlobal(t, body)
		if _, err := LoadGlobal(); err == nil || !strings.Contains(err.Error(), "config.yaml") {
			t.Errorf("%q: err = %v, want an error naming the file", body, err)
		}
	}
}
