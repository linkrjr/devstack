package stack

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/linkrjr/devstack/internal/catalog"
	"github.com/linkrjr/devstack/internal/config"
)

type parsedFile struct {
	Name     string                   `json:"name"`
	Services map[string]parsedService `json:"services"`
	Volumes  map[string]struct{}      `json:"volumes"`
}

type parsedService struct {
	Image         string            `json:"image"`
	ContainerName string            `json:"container_name"`
	Ports         []string          `json:"ports"`
	Environment   map[string]string `json:"environment"`
	Volumes       []string          `json:"volumes"`
	Entrypoint    []string          `json:"entrypoint"`
	Labels        map[string]string `json:"labels"`
	ExtraHosts    []string          `json:"extra_hosts"`
	DependsOn     map[string]struct {
		Condition string `json:"condition"`
	} `json:"depends_on"`
	Healthcheck struct {
		Test []string `json:"test"`
	} `json:"healthcheck"`
}

func spec(t *testing.T, name string) config.Resolved {
	t.Helper()
	for _, s := range catalog.All() {
		if s.Name == name {
			return config.Resolved{Service: s, Version: s.Version, Values: s.Defaults()}
		}
	}
	t.Fatalf("no service %q", name)
	return config.Resolved{}
}

func definition(t *testing.T, project string, specs ...config.Resolved) parsedFile {
	t.Helper()
	b, err := Definition(project, specs)
	if err != nil {
		t.Fatal(err)
	}
	var f parsedFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("definition is not valid JSON: %v\n%s", err, b)
	}
	return f
}

func TestDefinitionNamesTheComposeProject(t *testing.T) {
	if got := definition(t, "devstack-api-abc123", spec(t, "redis")).Name; got != "devstack-api-abc123" {
		t.Errorf("name = %q", got)
	}
}

func TestDefinitionContainsOnlyTheRequestedServices(t *testing.T) {
	f := definition(t, "p", spec(t, "redis"), spec(t, "mailpit"))
	if len(f.Services) != 2 || f.Services["redis"].Image == "" || f.Services["mailpit"].Image == "" {
		t.Errorf("services = %v, want exactly redis and mailpit", f.Services)
	}
}

func TestDefinitionCreatesOneComposeServiceForEveryContainerOfAService(t *testing.T) {
	f := definition(t, "p", spec(t, "elk"))
	for _, name := range []string{"elasticsearch", "logstash", "kibana"} {
		if _, ok := f.Services[name]; !ok {
			t.Errorf("missing compose service %q in %v", name, f.Services)
		}
	}
}

func TestDefinitionUsesTheRequestedVersionInTheImageTag(t *testing.T) {
	s := spec(t, "rabbitmq")
	s.Version = "3.13"
	if got, want := definition(t, "p", s).Services["rabbitmq"].Image, "rabbitmq:3.13-management"; got != want {
		t.Errorf("image = %q, want %q", got, want)
	}
}

func TestDefinitionPublishesPortsOnLoopbackOnly(t *testing.T) {
	got := definition(t, "p", spec(t, "rabbitmq")).Services["rabbitmq"].Ports
	want := []string{"127.0.0.1:5672:5672"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ports = %v, want %v", got, want)
	}
}

func TestDefinitionPublishesTheOverriddenHostPort(t *testing.T) {
	s := spec(t, "redis")
	s.Values.Port["redis"] = 6380
	if got, want := definition(t, "p", s).Services["redis"].Ports, []string{"127.0.0.1:6380:6379"}; !reflect.DeepEqual(got, want) {
		t.Errorf("ports = %v, want %v", got, want)
	}
}

func TestDefinitionRendersContainerEnvFromOverriddenCredentials(t *testing.T) {
	s := spec(t, "postgres")
	s.Values.Cred["password"] = "hunter2"
	if got := definition(t, "p", s).Services["postgres"].Environment["POSTGRES_PASSWORD"]; got != "hunter2" {
		t.Errorf("POSTGRES_PASSWORD = %q", got)
	}
}

func TestDefinitionEscapesDollarSignsSoComposeDoesNotInterpolateThem(t *testing.T) {
	s := spec(t, "postgres")
	s.Values.Cred["password"] = "pa$word"
	svc := definition(t, "p", s).Services["postgres"]
	if got := svc.Environment["POSTGRES_PASSWORD"]; got != "pa$$word" {
		t.Errorf("POSTGRES_PASSWORD = %q, want pa$$word", got)
	}
	if got := strings.Join(svc.Healthcheck.Test, " "); !strings.Contains(got, `"$$POSTGRES_USER"`) {
		t.Errorf("health check = %q, want $ escaped", got)
	}
}

func TestDefinitionEscapesDollarSignsInEntrypointsSoComposeDoesNotInterpolateThem(t *testing.T) {
	entrypoint := strings.Join(definition(t, "p", spec(t, "elk")).Services["kibana"].Entrypoint, " ")
	if !strings.Contains(entrypoint, "$$ELASTIC_PASSWORD") || strings.Contains(strings.ReplaceAll(entrypoint, "$$", ""), "$") {
		t.Errorf("entrypoint = %q, want every $ doubled", entrypoint)
	}
}

func TestDefinitionKeepsDataInANamedVolumeDeclaredAtTopLevel(t *testing.T) {
	f := definition(t, "p", spec(t, "postgres"))
	if got, want := f.Services["postgres"].Volumes, []string{"postgres-data:/var/lib/postgresql"}; !reflect.DeepEqual(got, want) {
		t.Errorf("volumes = %v, want %v", got, want)
	}
	if _, ok := f.Volumes["postgres-data"]; !ok {
		t.Errorf("top-level volumes = %v, missing postgres-data", f.Volumes)
	}
}

func TestDefinitionMountsNothingForContainersWithoutData(t *testing.T) {
	f := definition(t, "p", spec(t, "vault"))
	if len(f.Services["vault"].Volumes) != 0 || len(f.Volumes) != 0 {
		t.Errorf("vault got volumes %v / %v", f.Services["vault"].Volumes, f.Volumes)
	}
}

func TestDefinitionWaitsForDependenciesToBeHealthy(t *testing.T) {
	dep := definition(t, "p", spec(t, "elk")).Services["kibana"].DependsOn["elasticsearch"]
	if dep.Condition != "service_healthy" {
		t.Errorf("kibana depends_on elasticsearch condition = %q", dep.Condition)
	}
}

func TestDefinitionLabelsEachContainerWithItsCatalogService(t *testing.T) {
	if got := definition(t, "p", spec(t, "elk")).Services["kibana"].Labels["devstack.service"]; got != "elk" {
		t.Errorf("label devstack.service = %q, want elk", got)
	}
}

func TestDefinitionSetsTheHealthCheckFromTheCatalog(t *testing.T) {
	got := definition(t, "p", spec(t, "redis")).Services["redis"].Healthcheck.Test
	if want := []string{"CMD", "redis-cli", "ping"}; !reflect.DeepEqual(got, want) {
		t.Errorf("health check = %v, want %v", got, want)
	}
}

func TestDefinitionFailsOnATemplateThatDoesNotRender(t *testing.T) {
	s := spec(t, "postgres")
	delete(s.Values.Cred, "password")
	if _, err := Definition("p", []config.Resolved{s}); err == nil {
		t.Error("want error for missing credential, got nil")
	}
}

func replicating(t *testing.T, name string) config.Resolved {
	t.Helper()
	sp := spec(t, name)
	sp.Replica = true
	return sp
}

func TestDefinitionHasOnlyTheWriterWhenNotReplicating(t *testing.T) {
	f := definition(t, "p", spec(t, "postgres"))
	if _, ok := f.Services["postgres-reader"]; ok || len(f.Services["postgres"].Entrypoint) != 0 {
		t.Errorf("single-node definition = %+v, want a plain postgres only", f.Services)
	}
}

func TestDefinitionAddsAReaderWithItsOwnVolumeAndPortWhenReplicating(t *testing.T) {
	f := definition(t, "p", replicating(t, "postgres"))
	reader, ok := f.Services["postgres-reader"]
	if !ok {
		t.Fatalf("no postgres-reader in %v", f.Services)
	}
	if !reflect.DeepEqual(reader.Ports, []string{"127.0.0.1:5433:5432"}) {
		t.Errorf("reader ports = %v", reader.Ports)
	}
	if !reflect.DeepEqual(reader.Volumes, []string{"postgres-reader-data:/var/lib/postgresql"}) || f.Services["postgres"].Volumes[0] != "postgres-data:/var/lib/postgresql" {
		t.Errorf("volumes: reader %v, writer %v; want separate volumes, the writer's name unchanged", reader.Volumes, f.Services["postgres"].Volumes)
	}
	if _, ok := f.Volumes["postgres-reader-data"]; !ok {
		t.Errorf("top-level volumes = %v, want postgres-reader-data", f.Volumes)
	}
}

func TestDefinitionMakesTheReaderWaitForAHealthyWriter(t *testing.T) {
	f := definition(t, "p", replicating(t, "postgres"))
	if got := f.Services["postgres-reader"].DependsOn["postgres"].Condition; got != "service_healthy" {
		t.Errorf("reader depends_on condition = %q, want service_healthy", got)
	}
}

func TestDefinitionPublishesTheOverriddenReaderPort(t *testing.T) {
	sp := replicating(t, "postgres")
	sp.Values.Port["reader"] = 6543
	if got := definition(t, "p", sp).Services["postgres-reader"].Ports; !reflect.DeepEqual(got, []string{"127.0.0.1:6543:5432"}) {
		t.Errorf("reader ports = %v", got)
	}
}

func TestDefinitionKeepsDollarSignsOfTheReaderScriptsLiteral(t *testing.T) {
	f := definition(t, "p", replicating(t, "postgres"))
	if script := f.Services["postgres-reader"].Entrypoint[2]; !strings.Contains(script, `"$$PGDATA"`) {
		t.Errorf("reader entrypoint %q does not escape $PGDATA for Compose", script)
	}
}

func TestDefinitionPublishesTheMySQLReaderOnHostPort3307AndKeepsItsScriptDollarsLiteral(t *testing.T) {
	reader := definition(t, "p", replicating(t, "mysql")).Services["mysql-reader"]
	if !reflect.DeepEqual(reader.Ports, []string{"127.0.0.1:3307:3306"}) {
		t.Errorf("reader ports = %v", reader.Ports)
	}
	if script := reader.Entrypoint[2]; !strings.Contains(script, `"$$MYSQL_ROOT_PASSWORD"`) {
		t.Errorf("reader entrypoint %q does not escape $MYSQL_ROOT_PASSWORD for Compose", script)
	}
}

func TestDefinitionMapsHostDockerInternalToTheHostGatewayOnEveryContainer(t *testing.T) {
	f := definition(t, "p", spec(t, "elk"), replicating(t, "postgres"))
	for name, svc := range f.Services {
		if want := []string{"host.docker.internal:host-gateway"}; !reflect.DeepEqual(svc.ExtraHosts, want) {
			t.Errorf("%s extra_hosts = %v, want %v", name, svc.ExtraHosts, want)
		}
	}
}

func TestDefinitionAdvertisesKafkaToTheHostAndToTheStackNetwork(t *testing.T) {
	env := definition(t, "p", spec(t, "kafka")).Services["kafka"].Environment
	if got, want := env["KAFKA_ADVERTISED_LISTENERS"], "PLAINTEXT://localhost:9092,INTERNAL://kafka:19092"; got != want {
		t.Errorf("KAFKA_ADVERTISED_LISTENERS = %q, want %q", got, want)
	}
	if got, want := env["KAFKA_LISTENERS"], "PLAINTEXT://:9092,INTERNAL://:19092,CONTROLLER://:9093"; got != want {
		t.Errorf("KAFKA_LISTENERS = %q, want %q", got, want)
	}
	if got, want := env["KAFKA_LISTENER_SECURITY_PROTOCOL_MAP"], "CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT,INTERNAL:PLAINTEXT"; got != want {
		t.Errorf("KAFKA_LISTENER_SECURITY_PROTOCOL_MAP = %q, want %q", got, want)
	}
}

func TestDefinitionRecordsTheEffectiveSettingsInALabelOfEveryContainer(t *testing.T) {
	s := spec(t, "elk")
	s.Version = "8.19.0"
	s.Values.Port["kibana"] = 5602
	s.Values.Cred["password"] = "pa$word"
	for name, svc := range definition(t, "p", s).Services {
		var got Settings
		// Compose reads "$$" as "$", so the label is escaped like the environment.
		if err := json.Unmarshal([]byte(strings.ReplaceAll(svc.Labels["devstack.settings"], "$$", "$")), &got); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got.Version != "8.19.0" || got.Ports["kibana"] != 5602 || got.Credentials["password"] != "pa$word" {
			t.Errorf("%s: settings = %+v", name, got)
		}
	}
}

// withDatabase is the named service, exposed through the proxy, keeping its
// data in db ("" for the default).
func withDatabase(t *testing.T, name, db string) config.Resolved {
	sp := spec(t, name)
	sp.Database = db
	sp.Expose("p", 80)
	return sp
}

func TestDefinitionPointsAServiceAtThePostgresOfTheStack(t *testing.T) {
	pg := spec(t, "postgres")
	pg.Values.Cred["password"] = "p@ss"
	f := definition(t, "p", pg, withDatabase(t, "keycloak", "postgres"))
	kc := f.Services["keycloak"]
	for k, want := range map[string]string{"KC_DB": "postgres", "KC_DB_URL_HOST": "postgres", "KC_DB_URL_PORT": "5432", "KC_DB_URL_DATABASE": "keycloak", "KC_DB_PASSWORD": "p@ss"} {
		if kc.Environment[k] != want {
			t.Errorf("%s = %q, want %q", k, kc.Environment[k], want)
		}
	}
	if kc.DependsOn["keycloak-db"].Condition != "service_completed_successfully" {
		t.Errorf("keycloak depends_on = %v", kc.DependsOn)
	}
	setup := f.Services["keycloak-db"]
	if setup.Image != "postgres:18" || setup.DependsOn["postgres"].Condition != "service_healthy" || setup.Healthcheck.Test != nil {
		t.Errorf("keycloak-db = %+v", setup)
	}
}

func TestDefinitionTagsTheDatabaseSetupWithThePostgresVersionOfTheStack(t *testing.T) {
	pg := spec(t, "postgres")
	pg.Version = "16"
	if img := definition(t, "p", pg, withDatabase(t, "nocodb", "postgres")).Services["nocodb-db"].Image; img != "postgres:16" {
		t.Errorf("image = %q", img)
	}
}

func TestDefinitionMigratesOpenFGAAfterCreatingItsDatabase(t *testing.T) {
	f := definition(t, "p", spec(t, "postgres"), withDatabase(t, "openfga", "postgres"))
	m := f.Services["openfga-migrate"]
	if m.Image != "openfga/openfga:v1.22" || m.DependsOn["openfga-db"].Condition != "service_completed_successfully" ||
		!strings.Contains(m.Environment["OPENFGA_DATASTORE_URI"], "@postgres:5432/openfga") {
		t.Errorf("openfga-migrate = %+v", m)
	}
	if deps := f.Services["openfga"].DependsOn; len(deps) != 2 {
		t.Errorf("openfga depends_on = %v", deps)
	}
}

func TestDefinitionEscapesPostgresCredentialsInNocoDBsConnection(t *testing.T) {
	pg := spec(t, "postgres")
	pg.Values.Cred["password"] = "a&b=c"
	got := definition(t, "p", pg, withDatabase(t, "nocodb", "postgres")).Services["nocodb"].Environment["NC_DB"]
	if got != "pg://postgres:5432?u=postgres&p=a%26b%3Dc&d=nocodb" {
		t.Errorf("NC_DB = %q", got)
	}
}

func TestDefinitionFailsWhenTheDatabaseServiceIsMissing(t *testing.T) {
	_, err := Definition("p", []config.Resolved{withDatabase(t, "keycloak", "postgres")})
	if err == nil || !strings.Contains(err.Error(), "keycloak: keeps its data in postgres") {
		t.Errorf("err = %v", err)
	}
}

func TestDefinitionLeavesAnEmbeddedDatabaseServiceAlone(t *testing.T) {
	f := definition(t, "p", withDatabase(t, "keycloak", ""))
	if len(f.Services) != 1 || f.Services["keycloak"].Environment["KC_DB"] != "" {
		t.Errorf("services = %+v", f.Services)
	}
}

func TestDefinitionKeepsOpenFGAInSQLiteInItsVolumeByDefault(t *testing.T) {
	f := definition(t, "p", withDatabase(t, "openfga", ""))
	fga, m := f.Services["openfga"], f.Services["openfga-migrate"]
	if fga.Environment["OPENFGA_DATASTORE_ENGINE"] != "sqlite" || m.Environment["OPENFGA_DATASTORE_URI"] != fga.Environment["OPENFGA_DATASTORE_URI"] {
		t.Errorf("openfga env = %v, migrate env = %v", fga.Environment, m.Environment)
	}
	if fga.DependsOn["openfga-migrate"].Condition != "service_completed_successfully" || len(m.DependsOn) != 0 {
		t.Errorf("openfga depends_on = %v, migrate depends_on = %v", fga.DependsOn, m.DependsOn)
	}
	if !reflect.DeepEqual(m.Volumes, fga.Volumes) || len(f.Services) != 2 {
		t.Errorf("migrate volumes = %v, openfga volumes = %v; want the same one", m.Volumes, fga.Volumes)
	}
}

func TestDefinitionTagsTheLocalSupersetImageWithTheConfiguredVersion(t *testing.T) {
	sp := withDatabase(t, "superset", "")
	sp.Version = "6.0.0"
	if img := definition(t, "p", sp).Services["superset"].Image; img != "devstack/superset:6.0.0" {
		t.Errorf("image = %q, want devstack/superset:6.0.0", img)
	}
}

func TestDefinitionRunsSupersetInitInItsVolumeBeforeTheWebAppByDefault(t *testing.T) {
	f := definition(t, "p", withDatabase(t, "superset", ""))
	web, init := f.Services["superset"], f.Services["superset-init"]
	if init.Image != "devstack/superset:6.1.0" || web.Image != init.Image {
		t.Errorf("images = %q, %q; want the local devstack/superset:6.1.0 for both", web.Image, init.Image)
	}
	if web.DependsOn["superset-init"].Condition != "service_completed_successfully" || len(init.DependsOn) != 0 {
		t.Errorf("web depends_on = %v, init depends_on = %v", web.DependsOn, init.DependsOn)
	}
	if !reflect.DeepEqual(init.Volumes, web.Volumes) || len(web.Volumes) != 1 || len(f.Services) != 2 {
		t.Errorf("init volumes = %v, web volumes = %v; want the same one", init.Volumes, web.Volumes)
	}
	if init.Environment["SUPERSET_DATABASE_URI"] != web.Environment["SUPERSET_DATABASE_URI"] || !strings.HasPrefix(web.Environment["SUPERSET_DATABASE_URI"], "sqlite:///") {
		t.Errorf("uris: init %q, web %q", init.Environment["SUPERSET_DATABASE_URI"], web.Environment["SUPERSET_DATABASE_URI"])
	}
}

func TestDefinitionCreatesTheSupersetAdminFromTheCredentials(t *testing.T) {
	sp := withDatabase(t, "superset", "")
	sp.Values.Cred["user"], sp.Values.Cred["password"] = "u", "p$1"
	init := definition(t, "p", sp).Services["superset-init"]
	if init.Environment["SUPERSET_ADMIN_USER"] != "u" || init.Environment["SUPERSET_ADMIN_PASSWORD"] != "p$$1" { // Compose unescapes $$
		t.Errorf("init env = %v", init.Environment)
	}
}

func TestDefinitionKeepsSupersetsSecretKeyOutOfTheCredentials(t *testing.T) {
	sp := withDatabase(t, "superset", "")
	sp.Values.Cred["password"] = "other"
	if got := definition(t, "p", sp).Services["superset"].Environment["SUPERSET_SECRET_KEY"]; got == "" || got == "other" {
		t.Errorf("secret key = %q", got)
	}
}

func TestDefinitionKeepsSupersetsMetadataInASupersetDatabaseOnPostgres(t *testing.T) {
	pg := spec(t, "postgres")
	pg.Values.Cred["password"] = "a&b@c"
	f := definition(t, "p", pg, withDatabase(t, "superset", "postgres"))
	web, init := f.Services["superset"], f.Services["superset-init"]
	want := "postgresql+psycopg2://postgres:a&b%40c@postgres:5432/superset"
	if web.Environment["SUPERSET_DATABASE_URI"] != want || init.Environment["SUPERSET_DATABASE_URI"] != want {
		t.Errorf("uris: web %q, init %q; want %q", web.Environment["SUPERSET_DATABASE_URI"], init.Environment["SUPERSET_DATABASE_URI"], want)
	}
	if init.DependsOn["superset-db"].Condition != "service_completed_successfully" || len(web.DependsOn) != 2 {
		t.Errorf("init depends_on = %v, web depends_on = %v", init.DependsOn, web.DependsOn)
	}
}

func TestDefinitionLabelsSupersetsInitAndDatabaseContainersWithTheSupersetService(t *testing.T) {
	f := definition(t, "p", spec(t, "postgres"), withDatabase(t, "superset", "postgres"))
	for _, name := range []string{"superset", "superset-init", "superset-db"} {
		if got := f.Services[name].Labels["devstack.service"]; got != "superset" {
			t.Errorf("%s label devstack.service = %q, want superset", name, got)
		}
	}
}
