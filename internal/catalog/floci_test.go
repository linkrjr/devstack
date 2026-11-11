package catalog

import (
	"reflect"
	"testing"
)

// renderEnv renders s's env vars for project "app" with the proxy on port.
func renderEnv(t *testing.T, s Service, port int) map[string]string {
	t.Helper()
	v := s.Defaults()
	v.Expose(s.Routes(), "app", port)
	out := map[string]string{}
	for _, e := range s.Env {
		got, err := Render(e.Template, v)
		if err != nil {
			t.Fatalf("%s: %v", e.Key, err)
		}
		out[e.Key] = got
	}
	return out
}

func TestFlociRunsOneContainerAtFlociHostnameByDefault(t *testing.T) {
	s := Floci("aws", nil, false)
	if len(s.Containers) != 1 || s.Containers[0].Name != "floci" {
		t.Fatalf("containers = %+v, want one named floci", s.Containers)
	}
	c := s.Containers[0]
	if c.Image != "floci/floci" || s.Version != "2.4.0" || !c.DockerSocket {
		t.Errorf("container = %+v, version %s", c, s.Version)
	}
	if want := []Route{{Key: "floci", Sub: "floci", Port: 4566, LocalHost: true}}; !reflect.DeepEqual(c.Routes, want) {
		t.Errorf("routes = %+v, want %+v", c.Routes, want)
	}
	if c.VolumeName != "floci-aws-us-east-1-data" {
		t.Errorf("volume = %q, want the first region's", c.VolumeName)
	}
	if len(c.Ports) != 0 {
		t.Errorf("ports = %v, want none published", c.Ports)
	}
}

func TestFlociMultiRegionRunsOneContainerPerRegion(t *testing.T) {
	s := Floci("gcp", []string{"us-central1", "asia-east1"}, true)
	var names, subs, volumes []string
	for _, c := range s.Containers {
		names, subs, volumes = append(names, c.Name), append(subs, c.Routes[0].Sub), append(volumes, c.VolumeName)
		if !c.Routes[0].H2C {
			t.Errorf("%s: gcp route must use h2c for gRPC", c.Name)
		}
	}
	if want := []string{"floci-us-central1", "floci-asia-east1"}; !reflect.DeepEqual(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
	if want := []string{"us-central1.floci", "asia-east1.floci"}; !reflect.DeepEqual(subs, want) {
		t.Errorf("subs = %v, want %v", subs, want)
	}
	if want := []string{"floci-gcp-us-central1-data", "floci-gcp-asia-east1-data"}; !reflect.DeepEqual(volumes, want) {
		t.Errorf("volumes = %v, want %v", volumes, want)
	}
	if !reflect.DeepEqual(s.Regions, []string{"us-central1", "asia-east1"}) {
		t.Errorf("regions = %v", s.Regions)
	}
}

func TestFlociAWSEnvPointsAtTheFirstRegionAndListsEachRegion(t *testing.T) {
	got := renderEnv(t, Floci("aws", nil, true), 80)
	want := map[string]string{
		"AWS_ENDPOINT_URL":         "http://us-east-1.floci.app.localhost",
		"AWS_ACCESS_KEY_ID":        "test",
		"AWS_SECRET_ACCESS_KEY":    "test",
		"AWS_DEFAULT_REGION":       "us-east-1",
		"FLOCI_ENDPOINT_US_EAST_1": "http://us-east-1.floci.app.localhost",
		"FLOCI_ENDPOINT_EU_WEST_1": "http://eu-west-1.floci.app.localhost",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("env = %v, want %v", got, want)
	}
}

func TestFlociSingleRegionHasNoPerRegionKeys(t *testing.T) {
	got := renderEnv(t, Floci("aws", nil, false), 8080)
	if got["AWS_ENDPOINT_URL"] != "http://floci.app.localhost:8080" || got["AWS_DEFAULT_REGION"] != "us-east-1" {
		t.Errorf("env = %v", got)
	}
	if _, ok := got["FLOCI_ENDPOINT_US_EAST_1"]; ok {
		t.Error("single region prints a per-region key")
	}
}

func TestFlociGCPEnvUsesHostPortForEmulatorHosts(t *testing.T) {
	got := renderEnv(t, Floci("gcp", nil, false), 80)
	want := map[string]string{
		"PUBSUB_EMULATOR_HOST":         "floci.app.localhost:80",
		"FIRESTORE_EMULATOR_HOST":      "floci.app.localhost:80",
		"DATASTORE_EMULATOR_HOST":      "floci.app.localhost:80",
		"SECRET_MANAGER_EMULATOR_HOST": "floci.app.localhost:80",
		"STORAGE_EMULATOR_HOST":        "http://floci.app.localhost",
		"GOOGLE_CLOUD_PROJECT":         "floci-local",
		"GOOGLE_CLOUD_REGION":          "us-central1",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("env = %v, want %v", got, want)
	}
}

func TestFlociAzureEnvBuildsAConnectionString(t *testing.T) {
	got := renderEnv(t, Floci("azure", []string{"northeurope", "westus2"}, true), 80)
	blob := "http://northeurope.floci.app.localhost/devstoreaccount1"
	if got["AZURE_BLOB_ENDPOINT"] != blob || got["AZURE_QUEUE_ENDPOINT"] != blob+"-queue" || got["AZURE_LOCATION"] != "northeurope" {
		t.Errorf("env = %v", got)
	}
	want := "DefaultEndpointsProtocol=http;AccountName=devstoreaccount1;AccountKey=" + azuriteKey + ";BlobEndpoint=" + blob +
		";QueueEndpoint=" + blob + "-queue;TableEndpoint=" + blob + "-table;"
	if got["AZURE_STORAGE_CONNECTION_STRING"] != want {
		t.Errorf("connection string = %q, want %q", got["AZURE_STORAGE_CONNECTION_STRING"], want)
	}
	if got["FLOCI_ENDPOINT_WESTUS2"] != "http://westus2.floci.app.localhost" {
		t.Errorf("FLOCI_ENDPOINT_WESTUS2 = %q", got["FLOCI_ENDPOINT_WESTUS2"])
	}
}

func TestFlociContainerEnvNamespacesAndPointsBackThroughTheProxy(t *testing.T) {
	s := Floci("aws", nil, true)
	v := s.Defaults()
	v.Expose(s.Routes(), "app", 80)
	got := map[string]string{}
	for _, e := range s.Containers[1].Env {
		r, err := Render(e.Template, v)
		if err != nil {
			t.Fatal(err)
		}
		got[e.Key] = r
	}
	want := map[string]string{
		"FLOCI_STORAGE_MODE":              "persistent",
		"FLOCI_DOCKER_RESOURCE_NAMESPACE": "app-eu-west-1",
		"FLOCI_BASE_URL":                  "http://eu-west-1.floci.app.localhost",
		"FLOCI_DEFAULT_REGION":            "eu-west-1",
		"FLOCI_HOSTNAME":                  "eu-west-1.floci.app.localhost",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("env = %v, want %v", got, want)
	}
}

func TestFlociCredentialsDependOnTheCloud(t *testing.T) {
	for cloud, want := range map[string][]string{
		"aws":   {"access_key_id", "secret_access_key"},
		"gcp":   {"project_id"},
		"azure": {"account_name", "account_key"},
	} {
		var got []string
		for _, c := range Floci(cloud, nil, false).Credentials {
			got = append(got, c.Name)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s credentials = %v, want %v", cloud, got, want)
		}
	}
}

func TestRegionEnvKey(t *testing.T) {
	if got := RegionEnvKey("eu-west-1"); got != "FLOCI_ENDPOINT_EU_WEST_1" {
		t.Errorf("got %q", got)
	}
}

func TestIsFlociContainer(t *testing.T) {
	for name, want := range map[string]bool{"floci": true, "floci-us-east-1": true, "postgres": false, "flocix": false} {
		if got := IsFlociContainer(name); got != want {
			t.Errorf("IsFlociContainer(%q) = %v", name, got)
		}
	}
}

func TestExposeLeavesPort80OutOfURLsButNotAddrs(t *testing.T) {
	var v Values
	v.Expose([]Route{{Key: "ui", Sub: "mailpit"}}, "app", 80)
	if v.URL["ui"] != "http://mailpit.app.localhost" || v.Addr["ui"] != "mailpit.app.localhost:80" || v.Project != "app" {
		t.Errorf("values = %+v", v)
	}
	v.Expose([]Route{{Key: "ui", Sub: "mailpit"}}, "app", 8080)
	if v.URL["ui"] != "http://mailpit.app.localhost:8080" {
		t.Errorf("URL = %q", v.URL["ui"])
	}
}
