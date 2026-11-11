package catalog

import (
	"fmt"
	"strings"
)

// Cloud is a cloud the floci service can emulate. Each has its own image.
type Cloud struct {
	Name  string
	Label string
	// Regions are the default first and second region.
	Regions [2]string

	image, version string
	port           int
	// envPrefix starts the emulator's own settings (FLOCI_, FLOCI_GCP_, ...).
	envPrefix string
	h2c       bool
	// localHost is Route.LocalHost: floci (AWS) reads an S3 bucket out of
	// every *.localhost name it does not know as its own, and knowing the
	// hostname only covers names under it, so path-style S3 requests must
	// arrive as plain localhost. Bucket names under it still work.
	localHost   bool
	credentials []Credential
	// containerEnv is added to the emulator's environment.
	containerEnv []EnvVar
	// details and env are the connection lines and env vars, given the
	// route key and region of the first (default) region.
	details func(key, region string) []Detail
	env     func(key, region string) []EnvVar
}

// azuriteKey is the well-known development storage key; floci-az accepts any key.
const azuriteKey = "Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw=="

// routeURL and routeAddr are template references to a route's base URL and host:port.
func routeURL(key string) string  { return `{{index .URL "` + key + `"}}` }
func routeAddr(key string) string { return `{{index .Addr "` + key + `"}}` }

// Clouds are the clouds floci emulates, the default first.
func Clouds() []Cloud {
	return []Cloud{
		{
			Name: "aws", Label: "AWS", Regions: [2]string{"us-east-1", "eu-west-1"},
			image: "floci/floci", version: "2.4.0", port: 4566, envPrefix: "FLOCI_", localHost: true,
			credentials: []Credential{{"access_key_id", "test"}, {"secret_access_key", "test"}},
			details: func(key, region string) []Detail {
				return []Detail{{"Credentials", "{{.Cred.access_key_id}} / {{.Cred.secret_access_key}} (region " + region + ")"}}
			},
			env: func(key, region string) []EnvVar {
				return []EnvVar{
					{"AWS_ENDPOINT_URL", routeURL(key)},
					{"AWS_ACCESS_KEY_ID", "{{.Cred.access_key_id}}"},
					{"AWS_SECRET_ACCESS_KEY", "{{.Cred.secret_access_key}}"},
					{"AWS_DEFAULT_REGION", region},
				}
			},
		},
		{
			Name: "gcp", Label: "GCP", Regions: [2]string{"us-central1", "europe-west1"},
			image: "floci/floci-gcp", version: "0.12.0", port: 4588, envPrefix: "FLOCI_GCP_",
			// gRPC clients (Pub/Sub, Firestore) speak HTTP/2 only.
			h2c:          true,
			credentials:  []Credential{{"project_id", "floci-local"}},
			containerEnv: []EnvVar{{"FLOCI_GCP_DEFAULT_PROJECT_ID", "{{.Cred.project_id}}"}},
			details: func(key, region string) []Detail {
				return []Detail{{"Project", "{{.Cred.project_id}} (region " + region + ")"}}
			},
			env: func(key, region string) []EnvVar {
				return []EnvVar{
					{"PUBSUB_EMULATOR_HOST", routeAddr(key)},
					{"FIRESTORE_EMULATOR_HOST", routeAddr(key)},
					{"DATASTORE_EMULATOR_HOST", routeAddr(key)},
					{"SECRET_MANAGER_EMULATOR_HOST", routeAddr(key)},
					{"STORAGE_EMULATOR_HOST", routeURL(key)},
					{"GOOGLE_CLOUD_PROJECT", "{{.Cred.project_id}}"},
					{"GOOGLE_CLOUD_REGION", region},
				}
			},
		},
		{
			Name: "azure", Label: "Azure", Regions: [2]string{"eastus", "westeurope"},
			image: "floci/floci-az", version: "0.16.0", port: 4577, envPrefix: "FLOCI_AZ_",
			credentials: []Credential{{"account_name", "devstoreaccount1"}, {"account_key", azuriteKey}},
			details: func(key, region string) []Detail {
				return []Detail{{"Account", "{{.Cred.account_name}} (location " + region + ")"}}
			},
			env: func(key, region string) []EnvVar {
				blob := routeURL(key) + "/{{.Cred.account_name}}"
				return []EnvVar{
					{"AZURE_STORAGE_CONNECTION_STRING", "DefaultEndpointsProtocol=http;AccountName={{.Cred.account_name}};AccountKey={{.Cred.account_key}};" +
						"BlobEndpoint=" + blob + ";QueueEndpoint=" + blob + "-queue;TableEndpoint=" + blob + "-table;"},
					{"AZURE_BLOB_ENDPOINT", blob},
					{"AZURE_QUEUE_ENDPOINT", blob + "-queue"},
					{"AZURE_TABLE_ENDPOINT", blob + "-table"},
					{"AZURE_LOCATION", region},
				}
			},
		},
	}
}

// CloudByName returns the named cloud.
func CloudByName(name string) (Cloud, bool) {
	for _, c := range Clouds() {
		if c.Name == name {
			return c, true
		}
	}
	return Cloud{}, false
}

// CloudNames lists the cloud names, the default first.
func CloudNames() []string {
	var names []string
	for _, c := range Clouds() {
		names = append(names, c.Name)
	}
	return names
}

// IsFlociContainer reports whether a container name belongs to floci: the
// single "floci" or one "floci-<region>" per region.
func IsFlociContainer(name string) bool { return name == "floci" || strings.HasPrefix(name, "floci-") }

// Floci returns the floci service emulating cloud. regions are the first and
// second region (nil means the cloud's defaults); with multi both run, each
// in its own container at <region>.floci.<project>.localhost, otherwise only
// the first runs, at floci.<project>.localhost. An unknown cloud panics:
// callers validate it first.
func Floci(cloud string, regions []string, multi bool) Service {
	c, ok := CloudByName(cloud)
	if !ok {
		panic(fmt.Sprintf("catalog: unknown cloud %q", cloud))
	}
	if regions == nil {
		regions = c.Regions[:]
	}
	active := regions[:1]
	if multi {
		active = regions[:2]
	}
	s := Service{
		Name:        "floci",
		Description: "Local AWS, GCP or Azure emulator, optionally in two regions",
		Version:     c.version,
		Credentials: c.credentials,
		Cloud:       c.Name,
		Regions:     active,
	}
	for _, region := range active {
		name, key, sub := "floci", "floci", "floci"
		if multi {
			name, key, sub = "floci-"+region, region, region+".floci"
		}
		env := []EnvVar{
			// The default storage mode is memory-only.
			{c.envPrefix + "STORAGE_MODE", "persistent"},
			// Keeps the containers the emulator starts apart from other
			// projects' and the other region's.
			{c.envPrefix + "DOCKER_RESOURCE_NAMESPACE", "{{.Project}}-" + region},
			// URLs in responses (an SQS queue URL) point back through the proxy.
			{c.envPrefix + "BASE_URL", routeURL(key)},
		}
		if c.Name == "aws" {
			// The hostname makes bucket.<hostname> a virtual-hosted S3 request.
			env = append(env, EnvVar{"FLOCI_DEFAULT_REGION", region}, EnvVar{"FLOCI_HOSTNAME", HostName(sub, "{{.Project}}")})
		}
		s.Containers = append(s.Containers, Container{
			Name: name, Image: c.image,
			Routes:       []Route{{Key: key, Sub: sub, Port: c.port, H2C: c.h2c, LocalHost: c.localHost}},
			HealthCheck:  []string{"CMD", "/usr/local/bin/healthcheck.sh"},
			Env:          append(env, c.containerEnv...),
			Volume:       "/app/data",
			VolumeName:   "floci-" + c.Name + "-" + region + "-data",
			DockerSocket: true,
		})
		label := "Endpoint"
		if multi {
			label += " (" + region + ")"
		}
		s.Connection = append(s.Connection, Detail{label, routeURL(key)})
	}
	firstKey := s.Containers[0].Routes[0].Key
	s.Connection = append(s.Connection, c.details(firstKey, active[0])...)
	s.Env = c.env(firstKey, active[0])
	if multi {
		for i, region := range active {
			s.Env = append(s.Env, EnvVar{RegionEnvKey(region), routeURL(s.Containers[i].Routes[0].Key)})
		}
	}
	return s
}

// RegionEnvKey is the env var holding one region's endpoint, e.g.
// FLOCI_ENDPOINT_US_EAST_1.
func RegionEnvKey(region string) string {
	return "FLOCI_ENDPOINT_" + strings.ToUpper(strings.ReplaceAll(region, "-", "_"))
}
