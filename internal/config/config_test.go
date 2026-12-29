package config

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/catalog"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func names(r []Resolved) []string {
	var out []string
	for _, s := range r {
		out = append(out, s.Service.Name)
	}
	return out
}

func TestLoadReturnsNilWhenThereIsNoConfigFile(t *testing.T) {
	f, err := Load(t.TempDir())
	if err != nil || f != nil {
		t.Fatalf("Load = %v, %v; want nil, nil", f, err)
	}
}

func TestLoadTreatsAnEmptyFileAsNoServices(t *testing.T) {
	f, err := Load(writeConfig(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(nil, f)
	if err != nil || got != nil {
		t.Fatalf("Resolve = %v, %v; want nil, nil", got, err)
	}
}

func TestLoadRejectsInvalidFilesNamingTheFile(t *testing.T) {
	tests := map[string]string{
		"bad syntax":            "services: [postgres\n",
		"unknown top-level key": "servces:\n  postgres:\n",
		"unknown override key":  "services:\n  postgres:\n    verison: \"16\"\n",
		"port not a number":     "services:\n  postgres:\n    ports:\n      postgres: abc\n",
		"ports not a map":       "services:\n  postgres:\n    ports: 5432\n",
		"services not a map":    "services: postgres\n",
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Load(writeConfig(t, body))
			if err == nil || !strings.Contains(err.Error(), FileName) {
				t.Fatalf("err = %v, want an error mentioning %s", err, FileName)
			}
		})
	}
}

func TestLoadFailsWhenTheFileIsUnreadable(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, FileName), 0o755); err != nil { // a directory cannot be read as a file
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("want an error for an unreadable config file")
	}
}

func TestResolveUsesServicesFromTheConfigFileInCatalogOrder(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  redis:\n  postgres:\n"))
	got, err := Resolve(nil, f)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"postgres", "redis"}; !reflect.DeepEqual(names(got), want) {
		t.Fatalf("services = %v, want %v", names(got), want)
	}
}

func TestResolvePrefersCommandLineNamesOverTheConfigFile(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  redis:\n"))
	got, err := Resolve([]string{"mailpit", "mailpit"}, f)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"mailpit"}; !reflect.DeepEqual(names(got), want) {
		t.Fatalf("services = %v, want %v", names(got), want)
	}
}

func TestResolveReturnsNoServicesWhenNeitherArgsNorConfigSelectAny(t *testing.T) {
	got, err := Resolve(nil, nil)
	if err != nil || got != nil {
		t.Fatalf("Resolve = %v, %v; want nil, nil", got, err)
	}
}

func TestResolveRejectsUnknownCommandLineNamesListingValidOnes(t *testing.T) {
	_, err := Resolve([]string{"postgres", "cassandra", "oracle"}, nil)
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{"cassandra", "oracle", "floci", "forgejo"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should mention %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "unknown service(s): postgres") {
		t.Errorf("known name reported as unknown: %v", err)
	}
}

func TestResolveRejectsUnknownNamesInTheConfigFile(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  cassandra:\n"))
	_, err := Resolve(nil, f)
	if err == nil || !strings.Contains(err.Error(), "cassandra") || !strings.Contains(err.Error(), "postgres") {
		t.Fatalf("err = %v, want unknown cassandra and the valid names", err)
	}
}

func TestResolveRejectsUnknownNamesInTheConfigFileEvenWhenArgsOverrideIt(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  cassandra:\n"))
	if _, err := Resolve([]string{"redis"}, f); err == nil {
		t.Fatal("want an error: the config file is invalid whatever the arguments say")
	}
}

func TestResolveAppliesVersionPortAndCredentialOverrides(t *testing.T) {
	f, _ := Load(writeConfig(t, `services:
  postgres:
    version: "16"
    ports:
      postgres: 6543
    credentials:
      password: s3cret
`))
	got, err := Resolve([]string{"postgres"}, f)
	if err != nil {
		t.Fatal(err)
	}
	r := got[0]
	if r.Version != "16" || r.Values.Port["postgres"] != 6543 || r.Values.Cred["password"] != "s3cret" {
		t.Errorf("overrides not applied: %+v", r)
	}
	if r.Values.Cred["user"] != "postgres" {
		t.Errorf("untouched credential lost its default: %+v", r.Values.Cred)
	}
}

func TestResolveUsesCatalogDefaultsWhenThereAreNoOverrides(t *testing.T) {
	got, err := Resolve([]string{"redis"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r := got[0]; r.Version != r.Service.Version || r.Values.Port["redis"] != 6379 {
		t.Errorf("defaults not used: %+v", r)
	}
}

func TestResolveAppliesConfigOverridesToServicesNamedOnTheCommandLine(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  redis:\n    ports:\n      redis: 7000\n"))
	got, err := Resolve([]string{"redis"}, f)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Values.Port["redis"] != 7000 {
		t.Errorf("port = %d, want 7000", got[0].Values.Port["redis"])
	}
}

func TestResolveRejectsOverridesThatDoNotExistForTheService(t *testing.T) {
	tests := map[string]string{
		"unknown port":       "services:\n  redis:\n    ports:\n      amqp: 1\n",
		"unknown credential": "services:\n  redis:\n    credentials:\n      password: x\n",
		"port out of range":  "services:\n  redis:\n    ports:\n      redis: 70000\n",
		"empty version":      "services:\n  redis:\n    version: \"\"\n",
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			f, err := Load(writeConfig(t, body))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Resolve(nil, f); err == nil || !strings.Contains(err.Error(), "redis") {
				t.Fatalf("err = %v, want an error naming redis", err)
			}
		})
	}
}

func TestResolveRejectsOverridesWithAClearReasonNamingTheService(t *testing.T) {
	tests := map[string]struct{ body, want string }{
		"elk user is fixed":          {"services:\n  elk:\n    credentials:\n      user: admin\n", `elk: credential "user" cannot be overridden`},
		"mysql user is fixed":        {"services:\n  mysql:\n    credentials:\n      user: app\n", `mysql: credential "user" cannot be overridden`},
		"elk password too short":     {"services:\n  elk:\n    credentials:\n      password: abc12\n", `elk: credential "password" must be at least 6 characters`},
		"forgejo password too short": {"services:\n  forgejo:\n    credentials:\n      password: abc1234\n", `forgejo: credential "password" must be at least 8 characters`},
		"elk password with a space":  {"services:\n  elk:\n    credentials:\n      password: \"sp ace1\"\n", `elk: credential "password" must not contain whitespace`},
		"empty credential value":     {"services:\n  postgres:\n    credentials:\n      password: \"\"\n", `postgres: credential "password" must not be empty`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f, err := Load(writeConfig(t, tt.body))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Resolve(nil, f); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestResolveAcceptsAnElkPasswordOverride(t *testing.T) {
	f, err := Load(writeConfig(t, "services:\n  elk:\n    credentials:\n      password: s3cret\n"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(nil, f)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Values.Cred["password"] != "s3cret" || got[0].Values.Cred["user"] != "elastic" {
		t.Errorf("creds = %v, want password s3cret and user elastic", got[0].Values.Cred)
	}
}

func TestResolveRejectsALiteLLMMasterKeyThatDoesNotStartWithSk(t *testing.T) {
	for _, key := range []string{"devstack", "SK-upper", "s-k-"} {
		f, err := Load(writeConfig(t, "services:\n  litellm:\n    credentials:\n      master_key: "+key+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		_, err = Resolve(nil, f)
		if err == nil || !strings.Contains(err.Error(), `litellm: credential "master_key" must start with "sk-"`) {
			t.Errorf("master_key %q: err = %v, want it to say the key must start with \"sk-\"", key, err)
		}
	}
}

func TestResolveAppliesLiteLLMCredentialOverridesAndKeepsTheOtherDefaults(t *testing.T) {
	f, err := Load(writeConfig(t, "services:\n  litellm:\n    credentials:\n      master_key: sk-mine\n      password: pw\n"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(nil, f)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"master_key": "sk-mine", "user": "admin", "password": "pw"}
	if !reflect.DeepEqual(got[0].Values.Cred, want) {
		t.Errorf("creds = %v, want %v", got[0].Values.Cred, want)
	}
}

func TestResolveLiteLLMWithoutOverridesUsesTheDefaultMasterKey(t *testing.T) {
	got, err := Resolve([]string{"litellm"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Values.Cred["master_key"] != "sk-devstack" || got[0].Version != "v1.113.4" {
		t.Errorf("got %+v, want master_key sk-devstack at v1.113.4", got[0])
	}
}

func TestResolveAcceptsAForgejoPasswordOfExactlyTheMinimumLength(t *testing.T) {
	f, err := Load(writeConfig(t, "services:\n  forgejo:\n    credentials:\n      password: abcd1234\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(nil, f); err != nil {
		t.Fatal(err)
	}
}

func TestLoadRejectsAFileWithMoreThanOneYAMLDocument(t *testing.T) {
	_, err := Load(writeConfig(t, "services:\n  redis:\n---\nservices:\n  postgres:\n"))
	if err == nil || !strings.Contains(err.Error(), FileName) {
		t.Fatalf("err = %v, want an error mentioning %s", err, FileName)
	}
}

func TestResolveRunsAServiceWithReplicaTrueInTheConfigFileAsWriterAndReader(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  postgres:\n    replica: true\n"))
	got, err := Resolve(nil, f)
	if err != nil || len(got) != 1 || !got[0].Replica {
		t.Fatalf("Resolve = %+v, %v; want postgres with Replica set", got, err)
	}
}

func TestResolveRunsAServiceSingleNodeWhenReplicaIsFalseOrAbsent(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  postgres:\n    replica: false\n  redis:\n"))
	got, err := Resolve(nil, f)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range got {
		if r.Replica {
			t.Errorf("%s runs with a replica, want single node", r.Service.Name)
		}
	}
}

func TestResolveRunsServicesNamedOnTheCommandLineSingleNodeEvenWhenTheFileAsksForAReplica(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  postgres:\n    replica: true\n"))
	got, err := Resolve([]string{"postgres"}, f)
	if err != nil || len(got) != 1 || got[0].Replica {
		t.Fatalf("Resolve = %+v, %v; want postgres single node", got, err)
	}
}

func TestResolveRejectsReplicaOnAServiceWithoutReplicationNamingTheServiceAndTheSupportedOnes(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  redis:\n    replica: true\n"))
	_, err := Resolve(nil, f)
	if err == nil {
		t.Fatal("want a config error")
	}
	for _, want := range []string{FileName, "redis", "replica", "postgres"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q is missing %q", err, want)
		}
	}
}

func TestResolveRejectsAReplicaKeyWithNoValueOnAServiceWithoutReplication(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  redis:\n    replica:\n"))
	_, err := Resolve(nil, f)
	if err == nil || !strings.Contains(err.Error(), "redis") || !strings.Contains(err.Error(), "replica") {
		t.Fatalf("err = %v, want a replica config error naming redis", err)
	}
}

func TestResolveRunsAServiceSingleNodeWhenReplicaHasNoValue(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  postgres:\n    replica:\n"))
	got, err := Resolve(nil, f)
	if err != nil || len(got) != 1 || got[0].Replica {
		t.Fatalf("Resolve = %+v, %v; want postgres single node", got, err)
	}
}

func TestResolveRejectsAReplicaValueThatIsNotABoolean(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  postgres:\n    replica: maybe\n"))
	_, err := Resolve(nil, f)
	if err == nil || !strings.Contains(err.Error(), "replica must be true or false") {
		t.Fatalf("err = %v, want replica must be true or false", err)
	}
}

func TestResolveAllowsOverridingTheReaderPort(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  postgres:\n    replica: true\n    ports:\n      reader: 6543\n"))
	got, err := Resolve(nil, f)
	if err != nil || got[0].Values.Port["reader"] != 6543 {
		t.Fatalf("Resolve = %+v, %v; want reader port 6543", got, err)
	}
}

func TestResolveUsesTheDefaultOllamaModelWhenNoneAreConfigured(t *testing.T) {
	got, err := Resolve([]string{"ollama"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"llama3.2"}; !reflect.DeepEqual(got[0].Values.Models, want) {
		t.Errorf("models = %v, want %v", got[0].Values.Models, want)
	}
}

func TestResolveCarriesConfiguredModelsInOrderPullingDuplicatesOnce(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  ollama:\n    models: [b, a, b, c, a]\n"))
	got, err := Resolve(nil, f)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"b", "a", "c"}; !reflect.DeepEqual(got[0].Values.Models, want) {
		t.Errorf("models = %v, want %v", got[0].Values.Models, want)
	}
}

func TestResolveDoesNotShareTheCatalogDefaultModelsBetweenCalls(t *testing.T) {
	first, _ := Resolve([]string{"ollama"}, nil)
	first[0].Values.Models[0] = "changed"
	second, _ := Resolve([]string{"ollama"}, nil)
	if second[0].Values.Models[0] != "llama3.2" {
		t.Errorf("default models were mutated: %v", second[0].Values.Models)
	}
}

func TestResolveRejectsInvalidModelsNamingTheService(t *testing.T) {
	tests := map[string]struct{ body, want string }{
		"models on a service that takes none": {"services:\n  redis:\n    models: [llama3.2]\n", "redis: models is only supported for ollama"},
		"empty models list":                   {"services:\n  ollama:\n    models: []\n", "ollama: models must not be empty"},
		"blank model name":                    {"services:\n  ollama:\n    models: [\"\"]\n", "ollama: model names must not be empty"},
		"whitespace-only model name":          {"services:\n  ollama:\n    models: [\"  \"]\n", "ollama: model names must not be empty"},
		"model name starting with a dash":     {"services:\n  ollama:\n    models: [\"-x\"]\n", `ollama: model name "-x" must not start with "-"`},
		"models key with no value":            {"services:\n  ollama:\n    models:\n", "ollama: models must not be empty"},
		"models that is not a list":           {"services:\n  ollama:\n    models: llama3.2\n", "ollama: models must be a list of names"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f, err := Load(writeConfig(t, tt.body))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Resolve(nil, f); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

// resolved is the catalog service name with its default settings, as Resolve returns it.
func resolved(t *testing.T, name string) Resolved {
	t.Helper()
	got, err := Resolve([]string{name}, nil)
	if err != nil || len(got) != 1 {
		t.Fatalf("Resolve(%s) = %v, %v", name, got, err)
	}
	return got[0]
}

func TestMarshalWritesAServiceUsingOnlyDefaultsAsAKeyWithNothingAfterIt(t *testing.T) {
	got, err := Marshal([]Resolved{resolved(t, "redis")})
	if err != nil {
		t.Fatal(err)
	}
	if want := "services:\n  redis:\n"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMarshalListsOnlyTheVersionPortsAndCredentialsThatDifferFromTheDefaults(t *testing.T) {
	r := resolved(t, "postgres")
	r.Version = "16"
	r.Values.Port["postgres"] = 5433
	r.Values.Cred["password"] = "secret"
	got, err := Marshal([]Resolved{r})
	if err != nil {
		t.Fatal(err)
	}
	want := "services:\n  postgres:\n    version: \"16\"\n    ports:\n      postgres: 5433\n    credentials:\n      password: secret\n"
	if string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestMarshalSetsReplicaTrueForAReplicatingService(t *testing.T) {
	r := resolved(t, "mysql")
	r.Replica = true
	got, err := Marshal([]Resolved{r})
	if err != nil {
		t.Fatal(err)
	}
	if want := "services:\n  mysql:\n    replica: true\n"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMarshalListsTheModelsOfAService(t *testing.T) {
	r := resolved(t, "ollama")
	r.Values.Models = []string{"llama3.2:latest", "all-minilm:latest"}
	got, err := Marshal([]Resolved{r})
	if err != nil {
		t.Fatal(err)
	}
	if want := "services:\n  ollama:\n    models:\n      - llama3.2:latest\n      - all-minilm:latest\n"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMarshalSetsHostTrueForAServiceOnTheHost(t *testing.T) {
	r := resolved(t, "ollama")
	r.Host = true
	r.Values.Models = nil
	got, err := Marshal([]Resolved{r})
	if err != nil {
		t.Fatal(err)
	}
	if want := "services:\n  ollama:\n    host: true\n"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMarshalKeepsTheOrderOfTheServices(t *testing.T) {
	got, err := Marshal([]Resolved{resolved(t, "postgres"), resolved(t, "redis"), resolved(t, "mailpit")})
	if err != nil {
		t.Fatal(err)
	}
	if want := "services:\n  postgres:\n  redis:\n  mailpit:\n"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMarshalOutputLoadsAndResolvesToTheSameSettings(t *testing.T) {
	r := resolved(t, "postgres")
	r.Version = "16"
	r.Values.Port["postgres"] = 5433
	r.Values.Cred["password"] = "p: #ss"
	r.Replica = true
	r.Values.Port["reader"] = 5434
	body, err := Marshal([]Resolved{r, resolved(t, "redis")})
	if err != nil {
		t.Fatal(err)
	}
	f, err := Load(writeConfig(t, string(body)))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(nil, f)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Resolved{r, resolved(t, "redis")}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestResolveRunsOllamaOnTheHostWhenHostIsTrueInTheConfigFile(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  ollama:\n    host: true\n"))
	got, err := Resolve(nil, f)
	if err != nil || len(got) != 1 || !got[0].Host {
		t.Fatalf("Resolve = %+v, %v; want ollama with Host set", got, err)
	}
	if n := len(got[0].Containers()); n != 0 {
		t.Errorf("host ollama runs %d containers, want none", n)
	}
}

func TestResolveRunsOllamaNamedOnTheCommandLineInAContainerEvenWhenHostIsTrue(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  ollama:\n    host: true\n"))
	got, err := Resolve([]string{"ollama"}, f)
	if err != nil || len(got) != 1 || got[0].Host || len(got[0].Containers()) != 1 {
		t.Fatalf("Resolve = %+v, %v; want ollama in a container", got, err)
	}
}

func TestResolveRunsOllamaInAContainerWhenHostIsFalseOrHasNoValue(t *testing.T) {
	for _, body := range []string{"host: false", "host:", ""} {
		f, _ := Load(writeConfig(t, "services:\n  ollama:\n    "+body+"\n"))
		got, err := Resolve(nil, f)
		if err != nil || len(got) != 1 || got[0].Host || len(got[0].Containers()) != 1 {
			t.Errorf("%q: Resolve = %+v, %v; want ollama in a container", body, got, err)
		}
	}
}

func TestResolveRejectsHostOnAServiceThatIsNotOllamaNamingTheServiceAndOllama(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  redis:\n    host: true\n"))
	_, err := Resolve(nil, f)
	if err == nil {
		t.Fatal("want a config error")
	}
	for _, want := range []string{FileName, "redis", "host", "ollama"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q is missing %q", err, want)
		}
	}
}

func TestResolveRejectsAHostValueThatIsNotABoolean(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  ollama:\n    host: maybe\n"))
	_, err := Resolve(nil, f)
	if err == nil || !strings.Contains(err.Error(), "host must be true or false") {
		t.Fatalf("err = %v, want host must be true or false", err)
	}
}

func TestResolvedShowsHostConnectionDetailsForHostOllama(t *testing.T) {
	f, _ := Load(writeConfig(t, "services:\n  ollama:\n    host: true\n    ports:\n      api: 12000\n"))
	got, _ := Resolve(nil, f)
	var urls []string
	for _, d := range got[0].Connection() {
		v, err := catalog.Render(d.Template, got[0].Values)
		if err != nil {
			t.Fatal(err)
		}
		urls = append(urls, v)
	}
	for _, want := range []string{"http://localhost:12000", "http://host.docker.internal:12000"} {
		if !slices.Contains(urls, want) {
			t.Errorf("connection details %q are missing %q", urls, want)
		}
	}
}

func TestResolveKeepsAServiceInItsEmbeddedDatabaseByDefault(t *testing.T) {
	got, err := Resolve(nil, mustLoad(t, "services:\n  keycloak:\n"))
	if err != nil || len(got) != 1 || got[0].Database != "" || got[0].DatabaseService().Name != "h2" {
		t.Fatalf("Resolve = %+v, %v", got, err)
	}
}

func TestResolveAddsPostgresSingleNodeForAServiceKeepingItsDataThere(t *testing.T) {
	got, err := Resolve(nil, mustLoad(t, "services:\n  nocodb:\n    database: postgres\n  keycloak:\n    database: postgres\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names(got), []string{"postgres", "keycloak", "nocodb"}) || got[0].Replica {
		t.Errorf("Resolve = %v (postgres replica %v); want postgres added once, single node", names(got), got[0].Replica)
	}
}

func TestAServiceInPostgresWaitsForItsDatabaseToBeCreated(t *testing.T) {
	got, _ := Resolve(nil, mustLoad(t, "services:\n  keycloak:\n    database: postgres\n"))
	if got[1].DatabaseService().Service != "postgres" {
		t.Fatalf("keycloak database = %+v", got[1].DatabaseService())
	}
	if cs := got[1].Containers(); len(cs) != 2 || cs[1].Name != "keycloak-db" || !slices.Contains(cs[0].DependsOn, "keycloak-db") {
		t.Errorf("containers = %+v; want keycloak waiting for keycloak-db", cs)
	}
}

func TestResolveKeepsServicesNamedOnTheCommandLineInTheirEmbeddedDatabase(t *testing.T) {
	got, err := Resolve([]string{"keycloak"}, mustLoad(t, "services:\n  keycloak:\n    database: postgres\n"))
	if err != nil || !reflect.DeepEqual(names(got), []string{"keycloak"}) || got[0].Database != "" {
		t.Fatalf("Resolve = %v, %v", names(got), err)
	}
}

func TestResolveRejectsInvalidDatabases(t *testing.T) {
	tests := map[string]string{
		"services:\n  redis:\n    database: postgres\n": "redis: database is not supported (only keycloak, openfga, nocodb, superset, litellm, n8n, activepieces)",
		"services:\n  keycloak:\n    database: mysql\n": `keycloak: unknown database "mysql" (valid: h2, postgres)`,
		"services:\n  openfga:\n    database: \"\"\n":   `openfga: unknown database "" (valid: sqlite, postgres)`,
	}
	for body, want := range tests {
		_, err := Resolve(nil, mustLoad(t, body))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", body, err, want)
		}
	}
}

func TestMarshalWritesTheDatabaseOnlyWhenItIsNotTheDefault(t *testing.T) {
	rs, _ := Resolve([]string{"keycloak", "openfga"}, nil)
	rs[0].Database, rs[1].Database = "postgres", "sqlite"
	b, err := Marshal(rs)
	if err != nil || string(b) != "services:\n  keycloak:\n    database: postgres\n  openfga:\n" {
		t.Errorf("Marshal = %q, %v", b, err)
	}
}

func mustLoad(t *testing.T, body string) *File {
	t.Helper()
	f, err := Load(writeConfig(t, body))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestSupersetConnectionNamesItsMetadataStore(t *testing.T) {
	tests := map[string]string{"": "sqlite", "sqlite": "sqlite", "postgres": "postgres"}
	for db, want := range tests {
		got, err := Resolve(nil, mustLoad(t, "services:\n  superset:\n"+map[bool]string{true: "    database: " + db + "\n"}[db != ""]))
		if err != nil {
			t.Fatal(err)
		}
		var store string
		for _, r := range got {
			if r.Service.Name != "superset" {
				continue
			}
			for _, d := range r.Connection() {
				if d.Label == "Metadata store" {
					store = d.Template
				}
			}
		}
		if store != want {
			t.Errorf("database %q: metadata store = %q, want %q", db, store, want)
		}
	}
}

func TestResolveRejectsAnUnknownSupersetDatabase(t *testing.T) {
	_, err := Resolve(nil, mustLoad(t, "services:\n  superset:\n    database: mysql\n"))
	if err == nil || !strings.Contains(err.Error(), `superset: unknown database "mysql" (valid: sqlite, postgres)`) {
		t.Errorf("err = %v", err)
	}
}

func TestResolveRejectsAnN8NPasswordThatBreaksItsRules(t *testing.T) {
	tests := map[string]string{
		"Short1":                 "at least 8",
		strings.Repeat("A1", 33): "at most 64",
		"nodigitshere-A":         "a digit",
		"nouppercase-1":          "an uppercase letter",
	}
	for pw, want := range tests {
		_, err := Resolve(nil, mustLoad(t, "services:\n  n8n:\n    credentials:\n      password: "+pw+"\n"))
		if err == nil || !strings.Contains(err.Error(), "n8n: credential \"password\"") || !strings.Contains(err.Error(), want) {
			t.Errorf("password %q: err = %v, want it to name %q", pw, err, want)
		}
	}
}

func TestResolveAcceptsAnN8NPasswordOfEightToSixtyFourCharsWithADigitAndAnUppercaseLetter(t *testing.T) {
	for _, pw := range []string{"Abcdefg1", strings.Repeat("A1", 32)} {
		if _, err := Resolve(nil, mustLoad(t, "services:\n  n8n:\n    credentials:\n      password: "+pw+"\n")); err != nil {
			t.Errorf("password %q: %v", pw, err)
		}
	}
}

func TestResolveRejectsAnN8NEmailThatIsNotAnEmailAddress(t *testing.T) {
	for _, email := range []string{"admin", "admin@", "a b@example.com", "Me <me@example.com>"} {
		_, err := Resolve(nil, mustLoad(t, "services:\n  n8n:\n    credentials:\n      email: \""+email+"\"\n"))
		if err == nil || !strings.Contains(err.Error(), `n8n: credential "email" must be an email address`) {
			t.Errorf("email %q: err = %v", email, err)
		}
	}
	if _, err := Resolve(nil, mustLoad(t, "services:\n  n8n:\n    credentials:\n      email: me@example.com\n")); err != nil {
		t.Error(err)
	}
}

func TestResolveAddsPostgresForN8NKeepingItsDataThereAndNotWhenNamedOnTheCommandLine(t *testing.T) {
	f := mustLoad(t, "services:\n  n8n:\n    database: postgres\n")
	got, err := Resolve(nil, f)
	if err != nil || !reflect.DeepEqual(names(got), []string{"postgres", "n8n"}) || got[1].Database != "postgres" {
		t.Fatalf("Resolve = %v, %v", names(got), err)
	}
	if cs := got[1].Containers(); len(cs) != 2 || cs[1].Name != "n8n-db" || !slices.Contains(cs[0].DependsOn, "n8n-db") || cs[0].Env[len(cs[0].Env)-1].Key == "" {
		t.Errorf("containers = %+v", cs)
	}
	got, err = Resolve([]string{"n8n"}, f)
	if err != nil || !reflect.DeepEqual(names(got), []string{"n8n"}) || got[0].Database != "" {
		t.Errorf("named: Resolve = %v, %v", names(got), err)
	}
}

func TestResolveRejectsAnN8NDatabaseThatIsNotSQLiteOrPostgres(t *testing.T) {
	_, err := Resolve(nil, mustLoad(t, "services:\n  n8n:\n    database: mysql\n"))
	if err == nil || !strings.Contains(err.Error(), `n8n: unknown database "mysql" (valid: sqlite, postgres)`) {
		t.Errorf("err = %v", err)
	}
}

const n8nQueueYAML = "services:\n  n8n:\n    database: postgres\n    queue: true\n"

func TestResolveStartsN8NInQueueModeWithOneWorkerByDefaultAndTheConfiguredNumber(t *testing.T) {
	got, err := Resolve(nil, mustLoad(t, n8nQueueYAML))
	if err != nil {
		t.Fatal(err)
	}
	n := got[len(got)-1]
	if n.Service.Name != "n8n" || !n.Queue || n.Workers != 1 {
		t.Fatalf("n8n = queue %v workers %d", n.Queue, n.Workers)
	}
	got, err = Resolve(nil, mustLoad(t, n8nQueueYAML+"    workers: 3\n"))
	if err != nil || got[len(got)-1].Workers != 3 {
		t.Fatalf("workers: %v %v", got, err)
	}
	for _, r := range got {
		if r.Service.Name != "n8n" && r.Queue {
			t.Errorf("%s has queue", r.Service.Name)
		}
	}
}

func TestN8NInQueueModeRunsAWorkerPerWorkerAfterTheMainContainerWithoutRoutes(t *testing.T) {
	got, _ := Resolve(nil, mustLoad(t, n8nQueueYAML+"    workers: 2\n"))
	cs := got[len(got)-1].Containers()
	var names []string
	for _, c := range cs {
		names = append(names, c.Name)
	}
	if !reflect.DeepEqual(names, []string{"n8n", "n8n-worker-1", "n8n-worker-2", "n8n-db"}) {
		t.Fatalf("containers = %v", names)
	}
	env := func(c catalog.Container) map[string]string {
		m := map[string]string{}
		for _, e := range c.Env {
			m[e.Key] = e.Template
		}
		return m
	}
	main, w := env(cs[0]), env(cs[1])
	for _, k := range []string{"EXECUTIONS_MODE", "QUEUE_BULL_REDIS_HOST", "DB_TYPE", "N8N_ENCRYPTION_KEY"} {
		if main[k] == "" || w[k] != main[k] {
			t.Errorf("%s: main %q, worker %q", k, main[k], w[k])
		}
	}
	if main["OFFLOAD_MANUAL_EXECUTIONS_TO_WORKERS"] != "true" || w["OFFLOAD_MANUAL_EXECUTIONS_TO_WORKERS"] != "" {
		t.Errorf("offload: main %q, worker %q", main["OFFLOAD_MANUAL_EXECUTIONS_TO_WORKERS"], w["OFFLOAD_MANUAL_EXECUTIONS_TO_WORKERS"])
	}
	if !slices.Equal(cs[1].DependsOn, []string{"n8n"}) || len(cs[1].Routes) != 0 {
		t.Errorf("worker = %+v", cs[1])
	}
}

func TestN8NInQueueModeShowsTheModeAndWorkerCount(t *testing.T) {
	got, _ := Resolve(nil, mustLoad(t, n8nQueueYAML+"    workers: 2\n"))
	var found bool
	for _, d := range got[len(got)-1].Connection() {
		found = found || d.Template == "queue mode, 2 worker(s)"
	}
	if !found {
		t.Errorf("connection = %+v", got[len(got)-1].Connection())
	}
	single, _ := Resolve(nil, mustLoad(t, "services:\n  n8n:\n"))
	for _, d := range single[0].Connection() {
		if strings.Contains(d.Template, "queue") {
			t.Errorf("single n8n shows %+v", d)
		}
	}
}

func TestResolveRejectsInvalidN8NQueueSettings(t *testing.T) {
	tests := map[string]string{
		"services:\n  n8n:\n    queue: true\n":                       "n8n: queue mode needs database: postgres",
		"services:\n  n8n:\n    database: sqlite\n    queue: true\n": "n8n: queue mode needs database: postgres",
		"services:\n  n8n:\n    queue: maybe\n":                      "n8n: queue must be true or false",
		"services:\n  n8n:\n    workers: 2\n":                        "n8n: workers needs queue: true",
		"services:\n  n8n:\n    queue: false\n    workers: 2\n":      "n8n: workers needs queue: true",
		n8nQueueYAML + "    workers: 0\n":                            "n8n: workers must be a whole number from 1 to 8",
		n8nQueueYAML + "    workers: 9\n":                            "n8n: workers must be a whole number from 1 to 8",
		n8nQueueYAML + "    workers: 2.5\n":                          "n8n: workers must be a whole number from 1 to 8",
		n8nQueueYAML + "    workers: two\n":                          "n8n: workers must be a whole number from 1 to 8",
		"services:\n  redis:\n    queue: true\n":                     "redis: queue is not supported (only n8n, activepieces)",
		"services:\n  redis:\n    workers: 2\n":                      "redis: workers is not supported (only n8n, activepieces)",
	}
	for body, want := range tests {
		_, err := Resolve(nil, mustLoad(t, body))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", body, err, want)
		}
	}
	for _, ok := range []string{n8nQueueYAML + "    workers: 1\n", n8nQueueYAML + "    workers: 8\n", "services:\n  n8n:\n    queue: false\n"} {
		if _, err := Resolve(nil, mustLoad(t, ok)); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
}

func TestResolveDoesNotStartN8NInQueueModeWhenNamedOnTheCommandLine(t *testing.T) {
	got, err := Resolve([]string{"n8n"}, mustLoad(t, n8nQueueYAML))
	if err != nil || got[0].Queue || got[0].Workers != 0 || len(got[0].Containers()) != 1 {
		t.Errorf("Resolve = %+v, %v", got, err)
	}
}

// projectWith writes a devstack.yaml with body next to the given folders and
// loads it.
func projectWith(t *testing.T, body string, folders ...string) (*File, string) {
	t.Helper()
	dir := writeConfig(t, body)
	for _, f := range folders {
		if err := os.MkdirAll(filepath.Join(dir, f), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return f, dir
}

func TestResolveGivesN8NTheWorkflowsFolderRelativeToTheProjectFolder(t *testing.T) {
	f, dir := projectWith(t, "services:\n  n8n:\n    workflows: ./n8n\n", "n8n")
	got, err := Resolve(nil, f)
	if err != nil || got[0].Workflows != filepath.Join(dir, "n8n") {
		t.Fatalf("workflows = %q, %v; want %q", got[0].Workflows, err, filepath.Join(dir, "n8n"))
	}
	// Also when n8n is named on the command line: the folder is not a startup choice.
	got, err = Resolve([]string{"n8n"}, f)
	if err != nil || got[0].Workflows != filepath.Join(dir, "n8n") {
		t.Errorf("named: workflows = %q, %v", got[0].Workflows, err)
	}
	none, _ := Resolve(nil, mustLoad(t, "services:\n  n8n:\n"))
	if none[0].Workflows != "" {
		t.Errorf("workflows = %q without the key", none[0].Workflows)
	}
}

func TestResolveRejectsAWorkflowsFolderThatDoesNotExist(t *testing.T) {
	f, _ := projectWith(t, "services:\n  n8n:\n    workflows: ./nope\n")
	_, err := Resolve(nil, f)
	if err == nil || !strings.Contains(err.Error(), "n8n: workflows folder") || !strings.Contains(err.Error(), "nope") || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("err = %v", err)
	}
}

func TestResolveRejectsAWorkflowsFolderThatIsAFile(t *testing.T) {
	dir := writeConfig(t, "services:\n  n8n:\n    workflows: ./afile\n")
	if err := os.WriteFile(filepath.Join(dir, "afile"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(nil, f); err == nil || !strings.Contains(err.Error(), "is not a folder") {
		t.Errorf("err = %v", err)
	}
}

func TestResolveRejectsWorkflowsOnAnyServiceButN8N(t *testing.T) {
	f, _ := projectWith(t, "services:\n  redis:\n    workflows: ./n8n\n", "n8n")
	if _, err := Resolve(nil, f); err == nil || !strings.Contains(err.Error(), "redis: workflows is not supported (only n8n)") {
		t.Errorf("err = %v", err)
	}
}

func TestResolveRejectsAnEmptyWorkflowsFolder(t *testing.T) {
	_, err := Resolve(nil, mustLoad(t, "services:\n  n8n:\n    workflows: \"\"\n"))
	if err == nil || !strings.Contains(err.Error(), "n8n: workflows must not be empty") {
		t.Errorf("err = %v", err)
	}
}

func TestMarshalWritesN8NsQueueWorkersAndWorkflowsAndResolvesBackToTheSameSettings(t *testing.T) {
	dir := writeConfig(t, "services:\n  n8n:\n    database: postgres\n    queue: true\n    workers: 3\n    workflows: ./flows\n    credentials:\n      email: me@example.com\n      password: Secret-pass1\n")
	if err := os.Mkdir(filepath.Join(dir, "flows"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := Resolve(nil, f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Marshal(rs)
	if err != nil {
		t.Fatal(err)
	}
	want := "services:\n  postgres:\n  n8n:\n    credentials:\n      email: me@example.com\n      password: Secret-pass1\n    database: postgres\n    queue: true\n    workers: 3\n    workflows: ./flows\n"
	if string(b) != want {
		t.Fatalf("Marshal = %q, want %q", b, want)
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), b, 0o644); err != nil {
		t.Fatal(err)
	}
	f, _ = Load(dir)
	back, err := Resolve(nil, f)
	if err != nil {
		t.Fatal(err)
	}
	n := back[len(back)-1]
	if !n.Queue || n.Workers != 3 || n.Database != "postgres" || n.Values.Cred["email"] != "me@example.com" || n.Workflows != filepath.Join(dir, "flows") {
		t.Errorf("n8n = %+v", n)
	}
}

func TestMarshalLeavesOutQueueAndWorkersForN8NWithoutQueueMode(t *testing.T) {
	rs, _ := Resolve([]string{"n8n"}, nil)
	rs[0].Workers = 4 // not in queue mode: ignored
	b, _ := Marshal(rs)
	if string(b) != "services:\n  n8n:\n" {
		t.Errorf("Marshal = %q", b)
	}
}

func activepiecesPasswordYAML(pw string) string {
	return "services:\n  activepieces:\n    credentials:\n      password: \"" + pw + "\"\n"
}

func TestResolveRejectsAnActivepiecesPasswordThatBreaksItsRules(t *testing.T) { // AC10
	tests := map[string]string{
		"Sh0rt!":                   "at least 8 characters",
		strings.Repeat("Aa1!", 17): "at most 64 characters",
		"NOLOWERCASE-1":            "a lowercase letter",
		"nouppercase-1":            "an uppercase letter",
		"NoDigitsHere-":            "a digit",
		"NoSpecial1Chars":          "a special character",
	}
	for pw, want := range tests {
		_, err := Resolve(nil, mustLoad(t, activepiecesPasswordYAML(pw)))
		if err == nil || !strings.Contains(err.Error(), `activepieces: credential "password"`) || !strings.Contains(err.Error(), want) {
			t.Errorf("password %q: err = %v, want it to name %q", pw, err, want)
		}
	}
}

func TestResolveAcceptsAnActivepiecesPasswordOfEightToSixtyFourCharsWithEveryKindOfCharacter(t *testing.T) {
	for _, pw := range []string{"Abcdef1!", "Devstack-admin1", "Secret-pass1!", strings.Repeat("Aa1!", 16)} {
		if _, err := Resolve(nil, mustLoad(t, activepiecesPasswordYAML(pw))); err != nil {
			t.Errorf("password %q: %v", pw, err)
		}
	}
}

func TestResolveRejectsAnActivepiecesEmailThatIsNotAnEmailAddress(t *testing.T) { // AC10
	for _, email := range []string{"admin", "admin@", "a b@example.com", "Me <me@example.com>"} {
		_, err := Resolve(nil, mustLoad(t, "services:\n  activepieces:\n    credentials:\n      email: \""+email+"\"\n"))
		if err == nil || !strings.Contains(err.Error(), `activepieces: credential "email" must be an email address`) {
			t.Errorf("email %q: err = %v", email, err)
		}
	}
	if _, err := Resolve(nil, mustLoad(t, "services:\n  activepieces:\n    credentials:\n      email: me@example.com\n")); err != nil {
		t.Error(err)
	}
}

func TestResolveGivesActivepiecesTheOverriddenAdminLogin(t *testing.T) { // AC8
	got, err := Resolve(nil, mustLoad(t, "services:\n  activepieces:\n    credentials:\n      email: me@example.com\n      password: \"Secret-pass1!\"\n"))
	if err != nil || got[0].Values.Cred["email"] != "me@example.com" || got[0].Values.Cred["password"] != "Secret-pass1!" {
		t.Errorf("got %+v, err %v", got, err)
	}
}
