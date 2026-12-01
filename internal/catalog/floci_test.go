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
	if len(s.Containers) != 3 || s.Containers[0].Name != "floci" || s.Containers[1].Name != "floci-dash" || s.Containers[2].Name != "floci-ui" {
		t.Fatalf("containers = %+v, want floci, its dashboard and the console", s.Containers)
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
	for _, c := range s.Containers[:2] {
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

		"FLOCI_SERVICES_IAM_ENFORCEMENT_ENABLED":               "true",
		"FLOCI_SERVICES_ORGANIZATIONS_SCP_ENFORCEMENT_ENABLED": "true",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("env = %v, want %v", got, want)
	}
}

func TestFlociEnforcesAccessControlInEveryRegion(t *testing.T) {
	for cloud, want := range map[string]map[string]string{
		"aws": {
			"FLOCI_SERVICES_IAM_ENFORCEMENT_ENABLED":               "true",
			"FLOCI_SERVICES_ORGANIZATIONS_SCP_ENFORCEMENT_ENABLED": "true",
		},
		"gcp":   {"FLOCI_GCP_SERVICES_IAM_AUTHORIZATION_MODE": "enforce"},
		"azure": {"FLOCI_AZ_SERVICES_POLICY_ENFORCEMENT": "true"},
	} {
		for _, multi := range []bool{false, true} {
			for _, c := range Floci(cloud, nil, multi).Containers {
				if c.Name == flociDashName || c.Name == flociUIName {
					continue
				}
				env := map[string]string{}
				for _, e := range c.Env {
					env[e.Key] = e.Template
				}
				for k, v := range want {
					if env[k] != v {
						t.Errorf("%s %s: %s = %q, want %q", cloud, c.Name, k, env[k], v)
					}
				}
			}
		}
	}
}

func TestFlociAWSRunsADashboardAgainstTheFirstRegion(t *testing.T) {
	s := Floci("aws", []string{"eu-west-1", "us-west-2"}, true)
	if len(s.Containers) != 4 {
		t.Fatalf("containers = %d, want two regions, the dashboard and the console", len(s.Containers))
	}
	d := s.Containers[2]
	if d.Name != "floci-dash" || d.Ref(s.Version) != "ghcr.io/ofsazib/floci-dash:0.5.0" {
		t.Errorf("dashboard = %s %s", d.Name, d.Ref(s.Version))
	}
	if want := []Route{{Key: "floci-dash", Sub: "floci-dash", Port: 3000}}; !reflect.DeepEqual(d.Routes, want) {
		t.Errorf("routes = %+v, want %+v", d.Routes, want)
	}
	if !reflect.DeepEqual(d.DependsOn, []string{"floci-eu-west-1"}) || d.Volume != "" || len(d.Ports) != 0 {
		t.Errorf("dashboard = %+v", d)
	}
	v := s.Defaults()
	v.Expose(s.Routes(), "app", 80)
	env := map[string]string{}
	for _, e := range d.Env {
		if env[e.Key], _ = Render(e.Template, v); env[e.Key] == "" {
			t.Errorf("%s renders empty", e.Key)
		}
	}
	want := map[string]string{"FLOCI_URL": "http://floci-eu-west-1:4566", "AWS_REGION": "eu-west-1", "AWS_ACCESS_KEY_ID": "test", "AWS_SECRET_ACCESS_KEY": "test"}
	if !reflect.DeepEqual(env, want) {
		t.Errorf("env = %v, want %v", env, want)
	}
	found := false
	for _, c := range s.Connection {
		if c.Label == "Dashboard" {
			got, _ := Render(c.Template, v)
			found = got == "http://floci-dash.app.localhost"
		}
	}
	if !found {
		t.Errorf("connection = %+v, want Dashboard at http://floci-dash.app.localhost", s.Connection)
	}
	for _, cloud := range []string{"gcp", "azure"} {
		for _, c := range Floci(cloud, nil, true).Containers {
			if c.Name == "floci-dash" {
				t.Errorf("%s runs the AWS dashboard", cloud)
			}
		}
	}
}

func TestFlociRunsTheConsoleForEveryCloudAgainstTheFirstRegion(t *testing.T) {
	for cloud, want := range map[string]map[string]string{
		"aws": {
			"FLOCI_CLOUD": "aws", "FLOCI_ENDPOINT": "http://floci-ap-south-1:4566",
			"AWS_REGION": "ap-south-1", "AWS_ACCESS_KEY_ID": "test", "AWS_SECRET_ACCESS_KEY": "test",
		},
		"gcp": {
			"FLOCI_CLOUD": "gcp", "FLOCI_ENDPOINT": "http://floci-ap-south-1:4588",
			"FLOCI_GCP_PROJECT": "floci-local", "FLOCI_GCP_LOCATION": "ap-south-1",
		},
		"azure": {
			"FLOCI_CLOUD": "az", "FLOCI_ENDPOINT": "http://floci-ap-south-1:4577",
			"FLOCI_AZURE_ACCOUNT_NAME": "devstoreaccount1", "FLOCI_AZURE_LOCATION": "ap-south-1",
		},
	} {
		s := Floci(cloud, []string{"ap-south-1", "us-west-2"}, true)
		u := s.Containers[len(s.Containers)-1]
		if u.Name != "floci-ui" || u.Ref(s.Version) != "floci/floci-ui:0.9.0" || u.DockerSocket || u.Volume != "" {
			t.Errorf("%s: console = %+v", cloud, u)
		}
		if routes := []Route{{Key: "floci-ui", Sub: "floci-ui", Port: 4500}}; !reflect.DeepEqual(u.Routes, routes) {
			t.Errorf("%s: routes = %+v, want %+v", cloud, u.Routes, routes)
		}
		if !reflect.DeepEqual(u.DependsOn, []string{"floci-ap-south-1"}) {
			t.Errorf("%s: depends on %v", cloud, u.DependsOn)
		}
		v := s.Defaults()
		v.Expose(s.Routes(), "app", 80)
		got := map[string]string{}
		for _, e := range u.Env {
			r, err := Render(e.Template, v)
			if err != nil {
				t.Fatal(err)
			}
			got[e.Key] = r
		}
		want["CORS_ALLOWED_ORIGINS"] = "http://floci-ui.app.localhost"
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: env = %v, want %v", cloud, got, want)
		}
		console := ""
		for _, d := range s.Connection {
			if d.Label == "Console" {
				console, _ = Render(d.Template, v)
			}
		}
		if console != "http://floci-ui.app.localhost" {
			t.Errorf("%s: Console = %q", cloud, console)
		}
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
