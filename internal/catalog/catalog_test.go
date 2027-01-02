package catalog

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAllReturnsEveryV1ServiceInOrder(t *testing.T) {
	var got []string
	for _, s := range All() {
		got = append(got, s.Name)
	}
	want := []string{"floci", "postgres", "mysql", "mongodb", "redis", "rabbitmq", "mailpit", "elk", "vault", "kafka", "forgejo", "ollama", "keycloak", "openfga", "nocodb", "superset", "lgtm", "litellm", "n8n", "activepieces"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("service names = %v, want %v", got, want)
	}
}

func TestEveryServiceHasADashboardIcon(t *testing.T) {
	services := All()
	for _, c := range Clouds() {
		services = append(services, Floci(c.Name, nil, false))
	}
	for _, s := range services {
		t.Run(s.Name, func(t *testing.T) {
			if s.Icon == "" || s.Icon == FallbackIcon {
				t.Errorf("icon = %q, want one of the dashboard-icons or Simple Icons names", s.Icon)
			}
		})
	}
}

func TestEveryServiceHasTheDataLaterCommandsNeed(t *testing.T) {
	for _, s := range All() {
		t.Run(s.Name, func(t *testing.T) {
			if s.Description == "" || strings.Contains(s.Description, "\n") {
				t.Errorf("description must be one non-empty line, got %q", s.Description)
			}
			if s.Version == "" {
				t.Error("missing default version")
			}
			if len(s.Containers) == 0 {
				t.Fatal("no containers")
			}
			if len(s.Connection) == 0 || len(s.Env) == 0 {
				t.Error("missing connection details or env vars")
			}
			for _, c := range s.Containers {
				if c.Name == "" || c.Image == "" || len(c.HealthCheck) == 0 {
					t.Errorf("container %+v needs name, image and health check", c)
				}
			}
			if len(s.Ports()) == 0 && len(s.Routes()) == 0 {
				t.Error("no host ports or routes")
			}
		})
	}
}

func TestPortNamesAreUniquePerService(t *testing.T) {
	for _, s := range All() {
		seen := map[string]bool{}
		for _, p := range s.Ports() {
			if seen[p.Name] {
				t.Errorf("%s: duplicate port name %q", s.Name, p.Name)
			}
			seen[p.Name] = true
		}
	}
}

func TestDefaultHostPortsDoNotCollideAcrossServices(t *testing.T) {
	owner := map[int]string{}
	for _, s := range All() {
		for _, p := range s.Ports() {
			if o, ok := owner[p.Host]; ok {
				t.Errorf("host port %d used by both %s and %s", p.Host, o, s.Name)
			}
			owner[p.Host] = s.Name
		}
	}
}

// exposed is s's default values with its routes served for project "app" on port 80.
func exposed(s Service) Values {
	v := s.Defaults()
	v.Expose(s.Routes(), "app", 80)
	return v
}

func TestEveryTemplateRendersWithDefaultValues(t *testing.T) {
	for _, s := range All() {
		v := exposed(s)
		var tmpls []string
		for _, d := range s.Connection {
			tmpls = append(tmpls, d.Template)
		}
		for _, e := range s.Env {
			tmpls = append(tmpls, e.Template)
		}
		for _, tmpl := range tmpls {
			got, err := Render(tmpl, v)
			if err != nil || got == "" || strings.Contains(got, "<no value>") {
				t.Errorf("%s: Render(%q) = %q, %v", s.Name, tmpl, got, err)
			}
		}
	}
}

func TestEveryContainerEnvRendersWithDefaultValues(t *testing.T) {
	for _, s := range All() {
		for _, c := range s.Containers {
			for _, e := range c.Env {
				got, err := Render(e.Template, exposed(s))
				if err != nil || strings.Contains(got, "<no value>") {
					t.Errorf("%s/%s: Render(%q) = %q, %v", s.Name, c.Name, e.Template, got, err)
				}
			}
		}
	}
}

func TestServicesKeepingDataDeclareAVolume(t *testing.T) {
	for _, name := range []string{"floci", "postgres", "mysql", "mongodb", "redis", "rabbitmq", "mailpit", "kafka", "forgejo", "ollama", "keycloak", "openfga", "nocodb", "superset", "lgtm"} {
		if v := byName(t, name).Containers[0].Volume; v == "" {
			t.Errorf("%s: no volume, data would not survive down/up", name)
		}
	}
	if v := containerByName(t, "elk", "elasticsearch").Volume; v == "" {
		t.Error("elk/elasticsearch: no volume")
	}
}

func TestFlociWritesItsStateToDiskInsteadOfMemory(t *testing.T) {
	prefix := map[string]string{"aws": "FLOCI_", "gcp": "FLOCI_GCP_", "azure": "FLOCI_AZ_"}
	for _, cloud := range CloudNames() {
		found := false
		for _, e := range Floci(cloud, nil, false).Containers[0].Env {
			found = found || e.Key == prefix[cloud]+"STORAGE_MODE" && e.Template == "persistent"
		}
		if !found {
			t.Errorf("%s: floci does not set %sSTORAGE_MODE=persistent, its data is lost on down", cloud, prefix[cloud])
		}
	}
}

func TestKibanaWaitsForElasticsearch(t *testing.T) {
	if got := containerByName(t, "elk", "kibana").DependsOn; !reflect.DeepEqual(got, []string{"elasticsearch"}) {
		t.Errorf("kibana DependsOn = %v, want [elasticsearch]", got)
	}
}

func TestLogstashWaitsForElasticsearch(t *testing.T) {
	if got := containerByName(t, "elk", "logstash").DependsOn; !reflect.DeepEqual(got, []string{"elasticsearch"}) {
		t.Errorf("logstash DependsOn = %v, want [elasticsearch]", got)
	}
}

func logstashEnv(t *testing.T, key string) string {
	t.Helper()
	for _, e := range containerByName(t, "elk", "logstash").Env {
		if e.Key == key {
			got, err := Render(e.Template, byName(t, "elk").Defaults())
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
	}
	t.Fatalf("logstash has no env %s", key)
	return ""
}

func TestLogstashPipelineReadsBeatsAndWritesToElasticsearchAndStdout(t *testing.T) {
	cfg := logstashEnv(t, "CONFIG_STRING")
	for _, want := range []string{"beats { port => 5044 }", `hosts => ["http://elasticsearch:9200"]`, `user => "elastic"`, "stdout"} {
		if !strings.Contains(cfg, want) {
			t.Errorf("pipeline lacks %q:\n%s", want, cfg)
		}
	}
}

func TestLogstashPipelineTakesThePasswordFromTheEnvironmentSoSpecialCharactersSurvive(t *testing.T) {
	if cfg := logstashEnv(t, "CONFIG_STRING"); !strings.Contains(cfg, `password => "${ELASTIC_PASSWORD}"`) {
		t.Errorf("pipeline does not reference ${ELASTIC_PASSWORD}:\n%s", cfg)
	}
	if got := logstashEnv(t, "ELASTIC_PASSWORD"); got != "changeme" {
		t.Errorf("ELASTIC_PASSWORD = %q, want the configured password", got)
	}
}

func TestLogstashDisablesXPackMonitoringSoLogsHaveNoCredentialErrors(t *testing.T) {
	if got := logstashEnv(t, "XPACK_MONITORING_ENABLED"); got != "false" {
		t.Errorf("XPACK_MONITORING_ENABLED = %q, want false", got)
	}
}

func TestKibanaPasswordIsRenderedAsAJSONStringSoQuotesAndBackslashesSurvive(t *testing.T) {
	c := containerByName(t, "elk", "kibana")
	v := byName(t, "elk").Defaults()
	v.Cred["password"] = `p"a\ss$x`
	var got string
	for _, e := range c.Env {
		if e.Key == "KIBANA_PASSWORD_JSON" {
			got, _ = Render(e.Template, v)
		}
	}
	if want := `"p\"a\\ss$x"`; got != want {
		t.Errorf("KIBANA_PASSWORD_JSON = %q, want %q", got, want)
	}
	if !strings.Contains(strings.Join(c.Entrypoint, " "), `{\"password\":$KIBANA_PASSWORD_JSON}`) {
		t.Errorf("entrypoint does not send $KIBANA_PASSWORD_JSON as the password: %v", c.Entrypoint)
	}
}

func TestPostgresDatabaseURLUsesDefaultCredentialsAndPort(t *testing.T) {
	s := byName(t, "postgres")
	got, err := Render(s.Env[0].Template, s.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	if want := "postgres://postgres:postgres@localhost:5432/postgres"; got != want {
		t.Errorf("DATABASE_URL = %q, want %q", got, want)
	}
}

func TestMySQLEnvPrintsMYSQLURLFromDefaultsAndNotDATABASE_URL(t *testing.T) {
	s := byName(t, "mysql")
	if len(s.Env) != 1 || s.Env[0].Key != "MYSQL_URL" {
		t.Fatalf("env = %v, want only MYSQL_URL", s.Env)
	}
	got, err := Render(s.Env[0].Template, s.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	if want := "mysql://root:mysql@localhost:3306/devstack"; got != want {
		t.Errorf("MYSQL_URL = %q, want %q", got, want)
	}
}

func TestMySQLRunsVersion84AndCreatesTheConfiguredDatabaseAndRootPassword(t *testing.T) {
	s := byName(t, "mysql")
	c := s.Containers[0]
	if got, want := c.Ref(s.Version), "mysql:8.4"; got != want {
		t.Errorf("image = %q, want %q", got, want)
	}
	env := map[string]string{}
	for _, e := range c.Env {
		env[e.Key], _ = Render(e.Template, s.Defaults())
	}
	if env["MYSQL_ROOT_PASSWORD"] != "mysql" || env["MYSQL_DATABASE"] != "devstack" {
		t.Errorf("env = %v", env)
	}
}

func TestMySQLHealthCheckLogsInOverTCPWithTheConfiguredCredentials(t *testing.T) {
	// A bare ping or the socket would pass during the image's temporary init server.
	got := strings.Join(byName(t, "mysql").Containers[0].HealthCheck, " ")
	for _, want := range []string{"-h127.0.0.1", "MYSQL_PWD", "$MYSQL_ROOT_PASSWORD", "$MYSQL_DATABASE", "SELECT 1"} {
		if !strings.Contains(got, want) {
			t.Errorf("health check %q missing %q", got, want)
		}
	}
}

func TestRenderUsesOverriddenPortAndCredential(t *testing.T) {
	s := byName(t, "postgres")
	v := s.Defaults()
	v.Port["postgres"] = 6543
	v.Cred["password"] = "s3cret"
	got, _ := Render(s.Env[0].Template, v)
	if want := "postgres://postgres:s3cret@localhost:6543/postgres"; got != want {
		t.Errorf("DATABASE_URL = %q, want %q", got, want)
	}
}

func TestURLTemplatesEscapeReservedCharactersInOverriddenCredentials(t *testing.T) {
	tests := []struct{ service, host string }{
		{"postgres", "localhost:5432"},
		{"mysql", "localhost:3306"},
		{"rabbitmq", "localhost:5672"},
	}
	for _, tt := range tests {
		s := byName(t, tt.service)
		v := s.Defaults()
		v.Cred["user"] = "us/er"
		v.Cred["password"] = "p@ss/w:rd"
		got, err := Render(s.Env[0].Template, v)
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(got)
		if err != nil {
			t.Fatalf("%s: %q does not parse: %v", tt.service, got, err)
		}
		pw, _ := u.User.Password()
		if u.User.Username() != "us/er" || pw != "p@ss/w:rd" || u.Host != tt.host {
			t.Errorf("%s: %q parsed to user=%q password=%q host=%q", tt.service, got, u.User.Username(), pw, u.Host)
		}
	}
}

func TestMongodbURLAuthenticatesAgainstTheAdminDatabaseWithDefaultCredentials(t *testing.T) {
	s := byName(t, "mongodb")
	got, err := Render(s.Env[0].Template, s.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	if s.Env[0].Key != "MONGODB_URL" {
		t.Errorf("env key = %q, want MONGODB_URL", s.Env[0].Key)
	}
	if want := "mongodb://root:mongo@localhost:27017/?authSource=admin"; got != want {
		t.Errorf("MONGODB_URL = %q, want %q", got, want)
	}
}

func TestMongodbURLEscapesReservedCharactersInOverriddenCredentials(t *testing.T) {
	s := byName(t, "mongodb")
	v := s.Defaults()
	v.Cred["password"] = "p@ss/w:rd"
	got, _ := Render(s.Env[0].Template, v)
	u, err := url.Parse(got)
	if err != nil {
		t.Fatalf("%q does not parse: %v", got, err)
	}
	if pw, _ := u.User.Password(); pw != "p@ss/w:rd" || u.Host != "localhost:27017" {
		t.Errorf("%q parsed to password=%q host=%q", got, pw, u.Host)
	}
}

func TestContainerRefAppendsTagSuffixToVersion(t *testing.T) {
	c := byName(t, "rabbitmq").Containers[0]
	if got, want := c.Ref("4"), "rabbitmq:4-management"; got != want {
		t.Errorf("Ref = %q, want %q", got, want)
	}
}

func TestOllamaDefaultsToLlama32AndRendersItsAPIAndModelDetails(t *testing.T) {
	s := byName(t, "ollama")
	v := exposed(s)
	if !reflect.DeepEqual(v.Models, []string{"llama3.2"}) {
		t.Fatalf("default models = %v, want [llama3.2]", v.Models)
	}
	got := map[string]string{}
	for _, d := range s.Connection {
		r, err := Render(d.Template, v)
		if err != nil {
			t.Fatal(err)
		}
		got[d.Label] = r
	}
	if got["API"] != "http://ollama.app.localhost" || got["Models"] != "llama3.2" {
		t.Errorf("connection = %v", got)
	}
}

func TestOllamaModelsDetailListsEveryModelCommaSeparated(t *testing.T) {
	v := byName(t, "ollama").Defaults()
	v.Models = []string{"a", "b"}
	if got, err := Render("{{join .Models \", \"}}", v); err != nil || got != "a, b" {
		t.Errorf("got %q, %v; want %q", got, err, "a, b")
	}
}

func TestOllamaEnvPrintsOllamaHost(t *testing.T) {
	s := byName(t, "ollama")
	got, err := Render(s.Env[0].Template, exposed(s))
	if err != nil || s.Env[0].Key != "OLLAMA_HOST" || got != "http://ollama.app.localhost" {
		t.Errorf("%s = %q, %v", s.Env[0].Key, got, err)
	}
}

func TestOnlyOllamaDeclaresDefaultModels(t *testing.T) {
	for _, s := range All() {
		if has := len(s.Models) > 0; has != (s.Name == "ollama") {
			t.Errorf("%s: declares models = %v", s.Name, has)
		}
	}
}

func byName(t *testing.T, name string) Service {
	t.Helper()
	for _, s := range All() {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no service %q", name)
	return Service{}
}

func containerByName(t *testing.T, service, container string) Container {
	t.Helper()
	for _, c := range byName(t, service).Containers {
		if c.Name == container {
			return c
		}
	}
	t.Fatalf("no container %q in %q", container, service)
	return Container{}
}

func TestPostgresSupportsReplicationWithAReaderOnPort5433(t *testing.T) {
	s := byName(t, "postgres")
	if s.Replica == nil {
		t.Fatal("postgres declares no replication support")
	}
	if got := s.Defaults().Port["reader"]; got != 5433 {
		t.Errorf("default reader port = %d, want 5433", got)
	}
}

func TestServicesWithoutReplicationDeclareNone(t *testing.T) {
	if byName(t, "redis").Replica != nil {
		t.Error("redis must not support replication")
	}
}

func TestActiveContainersAreTheSingleNodeOnesWhenNotReplicating(t *testing.T) {
	s := byName(t, "postgres")
	got := s.Active(false)
	if len(got) != 1 || got[0].Name != "postgres" || got[0].Role != "" || len(got[0].Entrypoint) != 0 {
		t.Errorf("single-node containers = %+v, want the plain postgres container", got)
	}
}

func TestActiveContainersAreAWriterAndAReaderWhenReplicating(t *testing.T) {
	got := byName(t, "postgres").Active(true)
	if len(got) != 2 || got[0].Name != "postgres" || got[0].Role != "writer" || got[1].Name != "postgres-reader" || got[1].Role != "reader" {
		t.Fatalf("replicating containers = %+v, want writer postgres then reader postgres-reader", got)
	}
	if len(got[0].Entrypoint) == 0 {
		t.Error("the writer must be configured to accept replication connections")
	}
	if !reflect.DeepEqual(got[1].DependsOn, []string{"postgres"}) {
		t.Errorf("reader depends on %v, want the writer", got[1].DependsOn)
	}
}

func TestReplicatingConnectionShowsWriterAndReaderURLsAndEnvAddsTheReaderURL(t *testing.T) {
	s := byName(t, "postgres")
	v := s.Defaults()
	var urls []string
	for _, d := range s.ConnectionDetails(true) {
		r, err := Render(d.Template, v)
		if err != nil {
			t.Fatal(err)
		}
		urls = append(urls, d.Label+"="+r)
	}
	want := []string{
		"Writer URL=postgres://postgres:postgres@localhost:5432/postgres",
		"Reader URL=postgres://postgres:postgres@localhost:5433/postgres",
	}
	if !reflect.DeepEqual(urls, want) {
		t.Errorf("replicating connection = %v, want %v", urls, want)
	}
	var keys []string
	for _, e := range s.EnvVars(true) {
		keys = append(keys, e.Key)
	}
	if !reflect.DeepEqual(keys, []string{"DATABASE_URL", "DATABASE_READER_URL"}) {
		t.Errorf("replicating env keys = %v", keys)
	}
	if got := s.EnvVars(false); len(got) != 1 || got[0].Key != "DATABASE_URL" {
		t.Errorf("single-node env = %v, want only DATABASE_URL", got)
	}
}

// runReaderEntrypoint runs the postgres reader's entrypoint script against a
// data dir, with stand-ins for the tools it calls: pg_basebackup refuses a
// non-empty dir as the real one does, and the final exec leaves a marker.
func runReaderEntrypoint(t *testing.T, pgdata string) {
	t.Helper()
	bin := t.TempDir()
	stubs := map[string]string{
		"chown": "exit 0",
		"gosu":  `shift; exec "$@"`,
		"pg_basebackup": `while [ $# -gt 0 ]; do [ "$1" = -D ] && dir=$2; shift; done
[ -z "$(ls -A "$dir")" ] || exit 1
touch "$dir/PG_VERSION" "$dir/standby.signal"`,
		"docker-entrypoint.sh": `touch "$PGDATA/started"`,
	}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script := byName(t, "postgres").Replica.Reader.Entrypoint[2]
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "PGDATA=" + pgdata, "POSTGRES_USER=u", "POSTGRES_PASSWORD=p"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("entrypoint: %v\n%s", err, out)
	}
}

func dataDirWith(t *testing.T, files ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestPostgresReaderEntrypointClonesAgainWhenAnInterruptedCloneLeftPGVersionButNoStandbySignal(t *testing.T) {
	pgdata := dataDirWith(t, "PG_VERSION")
	runReaderEntrypoint(t, pgdata)
	if _, err := os.Stat(filepath.Join(pgdata, "standby.signal")); err != nil {
		t.Errorf("reader started without a complete clone: %v", err)
	}
}

func TestPostgresReaderEntrypointKeepsAFinishedClone(t *testing.T) {
	pgdata := dataDirWith(t, "PG_VERSION", "standby.signal", "keep")
	runReaderEntrypoint(t, pgdata)
	if _, err := os.Stat(filepath.Join(pgdata, "keep")); err != nil {
		t.Errorf("a finished clone was wiped: %v", err)
	}
}

func TestMySQLSupportsReplicationWithAReaderOnPort3307(t *testing.T) {
	s := byName(t, "mysql")
	if s.Replica == nil {
		t.Fatal("mysql declares no replication support")
	}
	if got := s.Defaults().Port["reader"]; got != 3307 {
		t.Errorf("default reader port = %d, want 3307", got)
	}
}

func TestMySQLWriterEntrypointStartsTheImageEntrypointWithBinaryLoggingForReplication(t *testing.T) {
	got := byName(t, "mysql").Active(true)
	if len(got) != 2 || got[0].Name != "mysql" || got[0].Role != "writer" || got[1].Name != "mysql-reader" || got[1].Role != "reader" {
		t.Fatalf("replicating containers = %+v, want writer mysql then reader mysql-reader", got)
	}
	// The entrypoint replaces the image's command, so it must name mysqld itself.
	if script := strings.Join(got[0].Entrypoint, " "); !strings.Contains(script, "docker-entrypoint.sh mysqld") || !strings.Contains(script, "--gtid-mode=ON") {
		t.Errorf("writer entrypoint = %q, want docker-entrypoint.sh mysqld with GTIDs on", script)
	}
	if !reflect.DeepEqual(got[1].DependsOn, []string{"mysql"}) {
		t.Errorf("reader depends on %v, want the writer", got[1].DependsOn)
	}
}

func TestMySQLReplicatingConnectionShowsWriterAndReaderURLsAndEnvAddsTheReaderURL(t *testing.T) {
	s := byName(t, "mysql")
	v := s.Defaults()
	var urls []string
	for _, d := range s.ConnectionDetails(true) {
		r, err := Render(d.Template, v)
		if err != nil {
			t.Fatal(err)
		}
		urls = append(urls, d.Label+"="+r)
	}
	want := []string{
		"Writer URL=mysql://root:mysql@localhost:3306/devstack",
		"Reader URL=mysql://root:mysql@localhost:3307/devstack",
	}
	if !reflect.DeepEqual(urls, want) {
		t.Errorf("replicating connection = %v, want %v", urls, want)
	}
	var keys []string
	for _, e := range s.EnvVars(true) {
		keys = append(keys, e.Key)
	}
	if !reflect.DeepEqual(keys, []string{"MYSQL_URL", "MYSQL_READER_URL"}) {
		t.Errorf("replicating env keys = %v", keys)
	}
}

func TestMySQLReaderHealthRequiresReadOnlyAndBothReplicationThreadsRunning(t *testing.T) {
	check := strings.Join(byName(t, "mysql").Replica.Reader.HealthCheck, " ")
	for _, want := range []string{"super_read_only", "replication_connection_status", "replication_applier_status"} {
		if !strings.Contains(check, want) {
			t.Errorf("reader health check %q does not check %s", check, want)
		}
	}
}

func TestMySQLReaderDoesNotCreateTheDatabaseItReplicatesFromTheWriter(t *testing.T) {
	for _, e := range byName(t, "mysql").Replica.Reader.Env {
		if e.Key == "MYSQL_DATABASE" {
			t.Error("reader creating the database itself would conflict with the writer's CREATE DATABASE")
		}
	}
}

// runMySQLReaderEntrypoint runs the reader's entrypoint script with stand-ins
// for the tools it calls: mysql appends its arguments to a log (and fails the first
// failures calls, like a server that is not up yet) and answers the two questions
// the script asks (replication configured: only when the environment says
// CONFIGURED=1; user databases: one per line of DATABASES, default devstack),
// mysqldump logs each argument in brackets and fails the first DUMP_FAILURES
// calls, docker-entrypoint.sh waits for START REPLICA to show up in that log (polling with the
// real sleep for up to 30s; the sleep stub only speeds up the script under test). env
// adds to the script's environment. It returns the log followed by the script's
// own output.
func runMySQLReaderEntrypoint(t *testing.T, failures int, env ...string) string {
	t.Helper()
	dir := t.TempDir()
	logFile := filepath.Join(dir, "sql.log")
	stubs := map[string]string{
		"mysql": fmt.Sprintf(`n=$(cat "$DIR/calls" 2>/dev/null || echo 0); echo $((n+1)) > "$DIR/calls"
[ "$n" -ge %d ] || exit 1
echo "$@" >> "$DIR/sql.log"
case "$*" in
*replication_connection_configuration*) echo "${CONFIGURED:-0}" ;;
*schemata*) case " $* " in
	*" -r "*) printf '%%s\n' "${DATABASES:-devstack}" ;;
	*) printf '%%s\n' "${DATABASES:-devstack}" | sed 's/\\/\\\\/g' ;; # batch mode escapes backslashes unless --raw
	esac ;;
esac`, failures),
		"mysqldump": `n=$(cat "$DIR/dumps" 2>/dev/null || echo 0); echo $((n+1)) > "$DIR/dumps"
printf mysqldump >> "$DIR/sql.log"; for a; do printf ' [%s]' "$a" >> "$DIR/sql.log"; done; echo >> "$DIR/sql.log"
[ "$n" -ge "${DUMP_FAILURES:-0}" ]`,
		"sha256sum":            "exec cksum", // not on macOS; any digest that follows its input will do
		"docker-entrypoint.sh": `for i in $(seq 300); do grep -q "START REPLICA" "$DIR/sql.log" 2>/dev/null && exit 0; /bin/sleep 0.1; done; exit 1`,
		"sleep":                "exit 0",
	}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("/bin/sh", "-c", byName(t, "mysql").Replica.Reader.Entrypoint[2])
	cmd.Env = append([]string{"PATH=" + dir + ":" + os.Getenv("PATH"), "DIR=" + dir, "MYSQL_ROOT_PASSWORD=p"}, env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("entrypoint: %v\n%s", err, out)
	}
	b, _ := os.ReadFile(logFile)
	return string(b) + string(out)
}

func TestMySQLReaderEntrypointPointsTheReaderAtTheWriterByContainerName(t *testing.T) {
	if log := runMySQLReaderEntrypoint(t, 0); !strings.Contains(log, "SOURCE_HOST='mysql'") || !strings.Contains(log, "super_read_only") {
		t.Errorf("reader SQL = %q, want a read-only reader replicating from mysql", log)
	}
}

func TestMySQLReaderEntrypointRetriesConfiguringUntilTheServersAreUp(t *testing.T) {
	if log := runMySQLReaderEntrypoint(t, 3); !strings.Contains(log, "START REPLICA") {
		t.Errorf("reader SQL = %q, want replication started after retries", log)
	}
}

func TestMySQLReplicationAccountIsNotTheRootLogin(t *testing.T) {
	log := runMySQLReaderEntrypoint(t, 0)
	if !strings.Contains(log, "CREATE USER IF NOT EXISTS 'devstack_repl'") || strings.Contains(log, "SOURCE_USER='root'") {
		t.Errorf("reader SQL = %q, want a dedicated devstack_repl account", log)
	}
}

func TestMySQLReaderKeepsItsRelayLogNameWhenTheContainerIsRecreated(t *testing.T) {
	// Without it the name follows the container's hostname, which changes on every down/up.
	if script := byName(t, "mysql").Replica.Reader.Entrypoint[2]; !strings.Contains(script, "--relay-log=mysql-reader-relay-bin") {
		t.Errorf("reader entrypoint %q does not fix the relay log name", script)
	}
}

func replicationPassword(t *testing.T, rootPassword string) string {
	t.Helper()
	log := runMySQLReaderEntrypoint(t, 0, "MYSQL_ROOT_PASSWORD="+rootPassword)
	_, rest, ok := strings.Cut(log, "IDENTIFIED BY '")
	if !ok {
		t.Fatalf("no replication account created in %q", log)
	}
	pw, _, _ := strings.Cut(rest, "'")
	if !strings.Contains(log, "SOURCE_PASSWORD='"+pw+"'") {
		t.Errorf("reader SQL = %q, want the replication source to use the account's password", log)
	}
	return pw
}

func TestMySQLReplicationPasswordFollowsTheConfiguredPassword(t *testing.T) {
	a, b := replicationPassword(t, "one"), replicationPassword(t, "two")
	if a == b || a == "" || a == "devstack-repl" || a == "one" {
		t.Errorf("replication passwords for different root passwords = %q, %q, want different derived values", a, b)
	}
}

func TestMySQLReaderCopiesTheWritersDataBeforeReplicatingWhenNotYetConfigured(t *testing.T) {
	log := runMySQLReaderEntrypoint(t, 0)
	if !strings.Contains(log, "mysqldump") || !strings.Contains(log, "--set-gtid-purged=ON") || !strings.Contains(log, "[--databases] [--] [devstack]") {
		t.Errorf("reader SQL = %q, want a GTID-aware copy of the writer's databases", log)
	}
	if strings.Index(log, "mysqldump") > strings.Index(log, "START REPLICA") {
		t.Errorf("reader SQL = %q, want the copy before replication starts", log)
	}
}

func TestMySQLReaderDoesNotCopyTheWritersDataAgainOnceConfigured(t *testing.T) {
	if log := runMySQLReaderEntrypoint(t, 0, "CONFIGURED=1"); strings.Contains(log, "mysqldump") {
		t.Errorf("reader SQL = %q, want no copy for a reader that already replicates", log)
	}
}

func TestMySQLReaderCopyKeepsADatabaseNameWithASpaceInOneArgument(t *testing.T) {
	log := runMySQLReaderEntrypoint(t, 0, "DATABASES=my db\nother")
	if !strings.Contains(log, "[--] [my db] [other]") {
		t.Errorf("reader SQL = %q, want each database name as one mysqldump argument", log)
	}
}

func TestMySQLReaderCopyDoesNotReadADatabaseNameStartingWithADashAsAnOption(t *testing.T) {
	log := runMySQLReaderEntrypoint(t, 0, "DATABASES=-x")
	if !strings.Contains(log, "[--] [-x]") {
		t.Errorf("reader SQL = %q, want the names after --", log)
	}
}

func TestMySQLReaderCopyDoesNotExpandGlobsInADatabaseName(t *testing.T) {
	log := runMySQLReaderEntrypoint(t, 0, "DATABASES=*")
	if !strings.Contains(log, "[--] [*]") {
		t.Errorf("reader SQL = %q, want the name passed literally", log)
	}
}

// Pins only the listing: the names reach mysqldump unescaped (tab names need it).
// mysqldump --routines still fails on a backslash name, a documented limitation.
func TestMySQLReaderCopyListsDatabaseNamesRaw(t *testing.T) {
	log := runMySQLReaderEntrypoint(t, 0, `DATABASES=b\s`)
	if !strings.Contains(log, `[--] [b\s]`) {
		t.Errorf("reader SQL = %q, want the name unescaped", log)
	}
}

func TestMySQLReaderCopyTriesAgainAfterAFailedDumpAndStartsReplicating(t *testing.T) {
	log := runMySQLReaderEntrypoint(t, 0, "DUMP_FAILURES=1")
	if got := strings.Count(log, "mysqldump ["); got != 2 || !strings.Contains(log, "START REPLICA") {
		t.Errorf("reader SQL = %q, want the dump retried (2 calls, got %d) and replication started", log, got)
	}
}

func TestMySQLReaderCopyReportsEachFailedAttemptSoTheLogsShowWhy(t *testing.T) {
	log := runMySQLReaderEntrypoint(t, 0, "DUMP_FAILURES=2")
	if got := strings.Count(log, "devstack: copying the writer's databases failed"); got != 2 {
		t.Errorf("output = %q, want one message per failed attempt (2), got %d", log, got)
	}
}

func TestKafkaBrokerNamesItsInNetworkPortAndOtherServicesHaveNone(t *testing.T) {
	if got := byName(t, "kafka").InternalPorts["broker"]; got != 19092 {
		t.Errorf("kafka InternalPorts[broker] = %d, want 19092", got)
	}
	if got := byName(t, "redis").InternalPorts; len(got) != 0 {
		t.Errorf("redis InternalPorts = %v, want none", got)
	}
}

func TestRenderInNetworkReachesAServiceByContainerNameAndContainerPort(t *testing.T) {
	redis := byName(t, "redis")
	got, err := redis.RenderInNetwork(redis.Env[0], redis.Defaults())
	if err != nil || got != "redis://redis:6379" {
		t.Errorf("REDIS_URL = %q, %v; want redis://redis:6379", got, err)
	}
}

func TestRenderInNetworkUsesTheContainerPortNotTheOverriddenHostPort(t *testing.T) {
	redis := byName(t, "redis")
	v := redis.Defaults()
	v.Port["redis"] = 16379
	got, _ := redis.RenderInNetwork(redis.Env[0], v)
	if got != "redis://redis:6379" {
		t.Errorf("REDIS_URL = %q, want container port 6379", got)
	}
}

func TestRenderInNetworkUsesKafkasInNetworkListener(t *testing.T) {
	kafka := byName(t, "kafka")
	got, _ := kafka.RenderInNetwork(kafka.Env[0], kafka.Defaults())
	if got != "kafka:19092" {
		t.Errorf("KAFKA_BROKERS = %q, want kafka:19092", got)
	}
}

func TestRenderInNetworkPicksTheOwningContainerAndKeepsProxyHostnamesOnPort80(t *testing.T) {
	elk := byName(t, "elk")
	want := map[string]string{
		"ELASTICSEARCH_URL": "http://elasticsearch.app.localhost",
		"LOGSTASH_HOST":     "logstash:5044",
		"KIBANA_URL":        "http://kibana.app.localhost",
	}
	v := elk.Defaults()
	v.Expose(elk.Routes(), "app", 8080)
	for _, e := range elk.Env {
		if w, ok := want[e.Key]; ok {
			if got, _ := elk.RenderInNetwork(e, v); got != w {
				t.Errorf("%s = %q, want %q", e.Key, got, w)
			}
			delete(want, e.Key)
		}
	}
	if len(want) != 0 {
		t.Errorf("env vars not found: %v", want)
	}
}

func TestRenderInNetworkPointsTheReaderURLAtTheReaderContainer(t *testing.T) {
	pg := byName(t, "postgres")
	e := pg.Replica.Env[0]
	got, _ := pg.RenderInNetwork(e, pg.Defaults())
	if got != "postgres://postgres:postgres@postgres-reader:5432/postgres" {
		t.Errorf("DATABASE_READER_URL = %q", got)
	}
}

func TestRenderInNetworkLeavesAnEnvVarWithoutAHostAsRendered(t *testing.T) {
	vault := byName(t, "vault")
	got, _ := vault.RenderInNetwork(vault.Env[1], vault.Defaults())
	if got != "root" {
		t.Errorf("VAULT_TOKEN = %q, want root", got)
	}
}

func TestSupersetIsServedOnlyThroughTheProxyAtTheSupersetHostname(t *testing.T) {
	s := byName(t, "superset")
	if s.Version != "6.1.0" || len(s.Ports()) != 0 {
		t.Errorf("version = %q, ports = %v; want 6.1.0 and none", s.Version, s.Ports())
	}
	if r := s.Routes(); len(r) != 1 || r[0].Sub != "superset" || r[0].Port != 8088 {
		t.Errorf("routes = %+v; want superset on 8088", r)
	}
}

func TestSupersetAdminDefaultsToAdminAdminAndTheSecretKeyIsNotACredential(t *testing.T) {
	d := byName(t, "superset").Defaults()
	if d.Cred["user"] != "admin" || d.Cred["password"] != "admin" || len(d.Cred) != 2 {
		t.Errorf("credentials = %v; want only user and password, admin/admin", d.Cred)
	}
}

func TestSupersetEnvPrintsItsURLAndAdminLogin(t *testing.T) {
	s := byName(t, "superset")
	got := map[string]string{}
	for _, e := range s.Env {
		v, err := Render(e.Template, exposed(s))
		if err != nil {
			t.Fatal(err)
		}
		got[e.Key] = v
	}
	want := map[string]string{"SUPERSET_URL": "http://superset.app.localhost", "SUPERSET_ADMIN": "admin", "SUPERSET_ADMIN_PASSWORD": "admin"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("env = %v, want %v", got, want)
	}
}

func TestSupersetOffersSQLiteFirstThenPostgresWithItsOwnDatabase(t *testing.T) {
	dbs := byName(t, "superset").Databases
	if len(dbs) != 2 || dbs[0].Name != "sqlite" || dbs[0].Service != "" || dbs[1].Name != "postgres" || dbs[1].Service != "postgres" {
		t.Fatalf("databases = %+v", dbs)
	}
	if got := dbs[1].Setup[0].Name; got != "superset-db" {
		t.Errorf("first postgres setup container = %q, want superset-db", got)
	}
}

func TestSupersetInitRunsBeforeTheWebAppInBothDatabases(t *testing.T) {
	for _, db := range byName(t, "superset").Databases {
		var init *Container
		for i, c := range db.Setup {
			if c.Name == "superset-init" {
				init = &db.Setup[i]
			}
		}
		if init == nil || !init.OneShot || init.VolumeName != "superset-data" {
			t.Errorf("%s: init = %+v; want a one-shot sharing superset-data", db.Name, init)
		}
	}
}

func TestSupersetWebAppTrustsProxyHeadersWithoutTheForwardedPort(t *testing.T) {
	// Traefik reports its in-container port 80 as X-Forwarded-Port, which would
	// hide a proxy on another host port; the Host header already carries it.
	cfg := strings.Join(byName(t, "superset").Containers[0].Entrypoint, " ")
	for _, want := range []string{"ENABLE_PROXY_FIX = True", `"x_port": 0`, `"x_host": 1`, `"x_proto": 1`} {
		if !strings.Contains(cfg, want) {
			t.Errorf("entrypoint lacks %q", want)
		}
	}
}

func TestSupersetUsesAFixedSecretKeyThatIsNotInTheCredentials(t *testing.T) {
	for _, e := range byName(t, "superset").Containers[0].Env {
		if e.Key == "SUPERSET_SECRET_KEY" && !strings.Contains(e.Template, "{{") && e.Template != "" {
			return
		}
	}
	t.Error("no fixed SUPERSET_SECRET_KEY on the web container")
}

func TestSupersetRunsALocalImageBuiltFromTheOfficialOneWithTheMySQLAndPostgresDrivers(t *testing.T) {
	s := byName(t, "superset")
	web := s.Containers[0]
	if web.Image != "devstack/superset" || web.Build == nil || web.Build.From != "apache/superset" {
		t.Fatalf("web = %q, build = %+v; want devstack/superset built from apache/superset", web.Image, web.Build)
	}
	steps := strings.Join(web.Build.Steps, "\n")
	for _, driver := range []string{"pymysql", "psycopg2-binary"} {
		if !strings.Contains(steps, driver) {
			t.Errorf("build steps %q do not install %s", steps, driver)
		}
	}
}

func TestSupersetConfigAnswersTheMySQLdbImportItsMySQLEngineMakesWithPymysql(t *testing.T) {
	web := byName(t, "superset").Containers[0]
	if script := strings.Join(web.Entrypoint, " "); !strings.Contains(script, "pymysql.install_as_MySQLdb()") {
		t.Errorf("entrypoint %q does not install pymysql as MySQLdb, which Superset imports to type MySQL columns", script)
	}
}

func TestSupersetInitRunsTheSameLocalImageAsTheWebApp(t *testing.T) {
	s := byName(t, "superset")
	web := s.Containers[0]
	for _, db := range s.Databases {
		for _, c := range db.Setup {
			if c.Name == "superset-init" && (c.Image != web.Image || !reflect.DeepEqual(c.Build, web.Build)) {
				t.Errorf("%s: init image = %q, build = %+v; want the web app's", db.Name, c.Image, c.Build)
			}
		}
	}
}

func TestLGTMRunsOneContainerAtVersion0410WithDescriptionAndHostOTLPPorts(t *testing.T) {
	s := byName(t, "lgtm")
	if s.Version != "0.41.0" || len(s.Containers) != 1 || s.Containers[0].Name != "lgtm" || s.Containers[0].Image != "grafana/otel-lgtm" {
		t.Errorf("version = %q, containers = %+v; want one lgtm container of grafana/otel-lgtm 0.41.0", s.Version, s.Containers)
	}
	if want := "Grafana LGTM: Grafana, Loki, Tempo, Prometheus and an OpenTelemetry collector"; s.Description != want {
		t.Errorf("description = %q, want %q", s.Description, want)
	}
	want := []Port{{"otlp_grpc", 4317, 4317}, {"otlp_http", 4318, 4318}}
	if !reflect.DeepEqual(s.Ports(), want) {
		t.Errorf("ports = %+v, want %+v", s.Ports(), want)
	}
}

func TestLGTMServesGrafanaOnlyThroughTheProxyAtTheGrafanaHostname(t *testing.T) {
	r := byName(t, "lgtm").Routes()
	if len(r) != 1 || r[0].Sub != "grafana" || r[0].Port != 3000 || r[0].Key != "web" {
		t.Errorf("routes = %+v; want web at grafana on 3000", r)
	}
}

func TestLGTMGrafanaRootURLIsTheProxyURLIncludingANonDefaultProxyPort(t *testing.T) {
	s := byName(t, "lgtm")
	for port, want := range map[int]string{80: "http://grafana.app.localhost", 8080: "http://grafana.app.localhost:8080"} {
		v := s.Defaults()
		v.Expose(s.Routes(), "app", port)
		if got := containerEnv(t, s, v)["GF_SERVER_ROOT_URL"]; got != want {
			t.Errorf("proxy port %d: GF_SERVER_ROOT_URL = %q, want %q", port, got, want)
		}
	}
}

func TestLGTMDisablesAnonymousAccessAndTakesTheAdminLoginFromCredentials(t *testing.T) {
	s := byName(t, "lgtm")
	v := exposed(s)
	v.Cred = map[string]string{"user": "u", "password": "p"}
	got := containerEnv(t, s, v)
	if got["GF_AUTH_ANONYMOUS_ENABLED"] != "false" || got["GF_SECURITY_ADMIN_USER"] != "u" || got["GF_SECURITY_ADMIN_PASSWORD"] != "p" {
		t.Errorf("env = %v; want anonymous off and admin u/p", got)
	}
}

func TestLGTMCredentialsDefaultToAdminAdmin(t *testing.T) {
	d := byName(t, "lgtm").Defaults()
	if d.Cred["user"] != "admin" || d.Cred["password"] != "admin" || len(d.Cred) != 2 {
		t.Errorf("credentials = %v; want only user and password, admin/admin", d.Cred)
	}
}

func TestLGTMKeepsItsDataInTheLgtmDataVolume(t *testing.T) {
	c := byName(t, "lgtm").Containers[0]
	if c.Volume != "/data" || c.VolumeName != "lgtm-data" {
		t.Errorf("volume = %q named %q; want /data named lgtm-data", c.Volume, c.VolumeName)
	}
}

func TestLGTMHealthCheckWaitsForTheImageChecksAndBothOTLPReceivers(t *testing.T) {
	check := strings.Join(byName(t, "lgtm").Containers[0].HealthCheck, " ")
	for _, want := range []string{"/otel-lgtm/docker/healthcheck.sh", "/dev/tcp/127.0.0.1/4317", "/dev/tcp/127.0.0.1/4318"} {
		if !strings.Contains(check, want) {
			t.Errorf("health check %q lacks %q", check, want)
		}
	}
}

func TestLGTMConnectionShowsGrafanaWithLoginAndBothOTLPEndpoints(t *testing.T) {
	s := byName(t, "lgtm")
	var got []string
	for _, d := range s.Connection {
		v, err := Render(d.Template, exposed(s))
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, d.Label+": "+v)
	}
	want := []string{
		"Grafana: http://grafana.app.localhost (admin / admin)",
		"OTLP gRPC: localhost:4317",
		"OTLP HTTP: http://localhost:4318",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("connection = %v, want %v", got, want)
	}
}

func TestLGTMEnvPrintsGrafanaLoginAndTheOTLPHTTPEndpoint(t *testing.T) {
	s := byName(t, "lgtm")
	v := exposed(s)
	v.Port = map[string]int{"otlp_grpc": 4317, "otlp_http": 4999}
	got := map[string]string{}
	for _, e := range s.Env {
		r, err := Render(e.Template, v)
		if err != nil {
			t.Fatal(err)
		}
		got[e.Key] = r
	}
	want := map[string]string{
		"GRAFANA_URL": "http://grafana.app.localhost", "GRAFANA_ADMIN": "admin", "GRAFANA_ADMIN_PASSWORD": "admin",
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://localhost:4999", "OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("env = %v, want %v", got, want)
	}
}

func TestLGTMOTLPIsReachableOnTheNetworkAtContainerPortsAndGrafanaAtItsHostname(t *testing.T) {
	s := byName(t, "lgtm")
	v := s.Defaults()
	v.Project = "app"
	got, err := s.RenderInNetwork(EnvVar{"E", "{{.Host}}:{{.Port.otlp_http}} {{index .URL \"web\"}}"}, v)
	if err != nil {
		t.Fatal(err)
	}
	if want := "lgtm:4318 http://grafana.app.localhost"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// containerEnv renders the first container's environment with v.
func containerEnv(t *testing.T, s Service, v Values) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, e := range s.Containers[0].Env {
		r, err := Render(e.Template, v)
		if err != nil {
			t.Fatal(err)
		}
		out[e.Key] = r
	}
	return out
}

func TestLiteLLMRunsOneContainerOfTheV11134ImageWithADescription(t *testing.T) {
	s := byName(t, "litellm")
	if s.Version != "v1.113.4" || len(s.Containers) != 1 || s.Containers[0].Name != "litellm" {
		t.Fatalf("version = %q, containers = %+v; want one litellm container at v1.113.4", s.Version, s.Containers)
	}
	if got := s.Containers[0].Ref(s.Version); got != "ghcr.io/berriai/litellm:v1.113.4" {
		t.Errorf("image = %q, want ghcr.io/berriai/litellm:v1.113.4", got)
	}
	if s.Description == "" || strings.Contains(s.Description, "\n") {
		t.Errorf("description must be one non-empty line, got %q", s.Description)
	}
}

func TestLiteLLMPublishesNoHostPortAndIsServedOnlyThroughTheProxyAtTheLitellmHostname(t *testing.T) {
	s := byName(t, "litellm")
	if len(s.Ports()) != 0 {
		t.Errorf("ports = %+v, want none", s.Ports())
	}
	r := s.Routes()
	if len(r) != 1 || r[0].Key != "api" || r[0].Sub != "litellm" || r[0].Port != 4000 {
		t.Errorf("routes = %+v; want api at litellm on 4000", r)
	}
}

func TestLiteLLMKeepsNoDataByDefault(t *testing.T) {
	s := byName(t, "litellm")
	if v := s.Containers[0].Volume; v != "" {
		t.Errorf("volume = %q, want none: nothing is kept across down", v)
	}
	if d, ok := s.Database(""); !ok || d.Name != "none" || d.Service != "" || len(d.Env) != 0 || len(d.Setup) != 0 || len(d.Connection) != 0 {
		t.Errorf("default database = %+v, want \"none\" with no env, setup, connection or database service", d)
	}
}

func TestLiteLLMOffersNoDatabaseOrPostgresWithTheChecklistLabels(t *testing.T) {
	var got [][2]string
	for _, d := range byName(t, "litellm").Databases {
		got = append(got, [2]string{d.Name, d.Label})
	}
	want := [][2]string{{"none", "no database"}, {"postgres", "use the PostgreSQL database"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("databases = %v, want %v", got, want)
	}
}

func TestLiteLLMPostgresKeepsItsDataInALitellmDatabaseOfTheStacksPostgres(t *testing.T) {
	s := byName(t, "litellm")
	d, ok := s.Database("postgres")
	if !ok || d.Service != "postgres" {
		t.Fatalf("postgres database = %+v, %v", d, ok)
	}
	v := exposed(s)
	v.DB = map[string]string{"host": "postgres", "port": "5432", "user": "u", "password": "p@ss", "database": "postgres"}
	env := map[string]string{}
	for _, e := range d.Env {
		r, err := Render(e.Template, v)
		if err != nil {
			t.Fatal(err)
		}
		env[e.Key] = r
	}
	want := map[string]string{
		"DATABASE_URL":      "postgresql://u:p%40ss@postgres:5432/litellm",
		"STORE_MODEL_IN_DB": "True",
		"UI_USERNAME":       "admin",
		"UI_PASSWORD":       "admin",
	}
	if !reflect.DeepEqual(env, want) {
		t.Errorf("env = %v, want %v", env, want)
	}
	if len(d.Setup) != 1 || d.Setup[0].Name != "litellm-db" || !strings.Contains(strings.Join(d.Setup[0].Entrypoint, " "), `CREATE DATABASE "litellm"`) {
		t.Errorf("setup = %+v, want the one-shot that creates the litellm database", d.Setup)
	}
}

func TestLiteLLMPostgresUIUsesTheConfiguredUserAndPassword(t *testing.T) {
	s := byName(t, "litellm")
	d, _ := s.Database("postgres")
	v := exposed(s)
	v.Cred["user"], v.Cred["password"] = "me", "pw"
	v.DB = map[string]string{"host": "postgres", "port": "5432", "user": "u", "password": "p", "database": "postgres"}
	for _, e := range d.Env {
		if r, _ := Render(e.Template, v); e.Key == "UI_USERNAME" && r != "me" || e.Key == "UI_PASSWORD" && r != "pw" {
			t.Errorf("%s = %q", e.Key, r)
		}
	}
}

func TestLiteLLMPostgresConnectionShowsTheAdminUIWithItsLogin(t *testing.T) {
	s := byName(t, "litellm")
	d, _ := s.Database("postgres")
	if len(d.Connection) != 1 {
		t.Fatalf("connection = %+v", d.Connection)
	}
	got, err := Render(d.Connection[0].Template, exposed(s))
	if want := "http://litellm.app.localhost/ui (admin / admin)"; err != nil || d.Connection[0].Label != "Admin UI" || got != want {
		t.Errorf("%s: %q, %v; want %q", d.Connection[0].Label, got, err, want)
	}
}

func TestLiteLLMCredentialsDefaultToTheMasterKeySkDevstackAndAdminAdmin(t *testing.T) {
	d := byName(t, "litellm").Defaults()
	want := map[string]string{"master_key": "sk-devstack", "user": "admin", "password": "admin"}
	if !reflect.DeepEqual(d.Cred, want) {
		t.Errorf("credentials = %v, want %v", d.Cred, want)
	}
}

func TestLiteLLMContainerTakesTheMasterKeyFromCredentials(t *testing.T) {
	s := byName(t, "litellm")
	v := exposed(s)
	v.Cred["master_key"] = "sk-mine"
	if got := containerEnv(t, s, v)["LITELLM_MASTER_KEY"]; got != "sk-mine" {
		t.Errorf("LITELLM_MASTER_KEY = %q, want sk-mine", got)
	}
}

func TestLiteLLMHealthCheckAsksTheHealthEndpointWithoutNeedingCurl(t *testing.T) {
	check := strings.Join(byName(t, "litellm").Containers[0].HealthCheck, " ")
	if !strings.Contains(check, "python3") || !strings.Contains(check, "/health/readiness") {
		t.Errorf("health check %q should ask /health/readiness with python3 (the image has no curl or wget)", check)
	}
}

func TestLiteLLMEntrypointWritesTheGeneratedConfigAndStartsTheImageEntrypointWithIt(t *testing.T) {
	e := strings.Join(byName(t, "litellm").Containers[0].Entrypoint, " ")
	for _, want := range []string{"$" + LiteLLMConfigEnv, "/app/docker-entrypoint.sh", "--config", "--port 4000"} {
		if !strings.Contains(e, want) {
			t.Errorf("entrypoint %q lacks %q", e, want)
		}
	}
}

func TestLiteLLMConnectionShowsTheAPIURLOpenAIBaseURLMasterKeyAndNoModelsYet(t *testing.T) {
	s := byName(t, "litellm")
	var got []string
	for _, d := range s.Connection {
		v, err := Render(d.Template, exposed(s))
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, d.Label+": "+v)
	}
	want := []string{
		"API: http://litellm.app.localhost",
		"OpenAI base URL: http://litellm.app.localhost/v1",
		"Master key: sk-devstack",
		"Models: none",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("connection = %v, want %v", got, want)
	}
}

func TestLiteLLMConnectionListsTheRoutedModelNames(t *testing.T) {
	s := byName(t, "litellm")
	v := exposed(s)
	v.Routed = []string{"ollama/*", "llama3.2", "claude"}
	var models string
	for _, d := range s.Connection {
		if d.Label == "Models" {
			models, _ = Render(d.Template, v)
		}
	}
	if models != "ollama/*, llama3.2, claude" {
		t.Errorf("models = %q, want %q", models, "ollama/*, llama3.2, claude")
	}
}

func TestLiteLLMEnvPrintsTheURLTheOpenAIBaseURLAndTheMasterKeyAsTheOpenAIKey(t *testing.T) {
	s := byName(t, "litellm")
	v := exposed(s)
	v.Cred["master_key"] = "sk-mine"
	got := map[string]string{}
	for _, e := range s.Env {
		r, err := Render(e.Template, v)
		if err != nil {
			t.Fatal(err)
		}
		got[e.Key] = r
	}
	want := map[string]string{
		"LITELLM_URL": "http://litellm.app.localhost", "OPENAI_BASE_URL": "http://litellm.app.localhost/v1", "OPENAI_API_KEY": "sk-mine",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("env = %v, want %v", got, want)
	}
}

func TestLiteLLMEnvInTheNetworkUsesTheProxyHostnameOnPort80(t *testing.T) {
	s := byName(t, "litellm")
	v := s.Defaults()
	v.Project = "app"
	for _, e := range s.Env {
		got, err := s.RenderInNetwork(e, v)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{
			"LITELLM_URL": "http://litellm.app.localhost", "OPENAI_BASE_URL": "http://litellm.app.localhost/v1", "OPENAI_API_KEY": "sk-devstack",
		}[e.Key]
		if got != want {
			t.Errorf("%s = %q, want %q", e.Key, got, want)
		}
	}
}

func TestOnlyLiteLLMSendsTracesAndItSendsThemToLGTM(t *testing.T) {
	for _, s := range All() {
		if s.Name != "litellm" {
			if s.Traces != nil {
				t.Errorf("%s sends traces", s.Name)
			}
			continue
		}
		if s.Traces == nil || s.Traces.Service != "lgtm" || len(s.Traces.Connection) != 1 ||
			s.Traces.Connection[0].Label != "Traces" || s.Traces.Connection[0].Template != "sent to lgtm" {
			t.Errorf("litellm traces = %+v, want lgtm and the line \"Traces: sent to lgtm\"", s.Traces)
		}
	}
}

func TestOnlyLiteLLMCanCacheResponsesAndItDoesSoInRedis(t *testing.T) {
	for _, s := range All() {
		if s.Name != "litellm" {
			if s.Cache != nil {
				t.Errorf("%s offers a cache", s.Name)
			}
			continue
		}
		if s.Cache == nil || s.Cache.Service != "redis" || s.Cache.Label != "cache responses in Redis" {
			t.Errorf("litellm cache = %+v, want redis with the label \"cache responses in Redis\"", s.Cache)
		}
	}
}

func TestLiteLLMCacheConnectionSaysResponsesAreCachedInRedis(t *testing.T) {
	c := byName(t, "litellm").Cache
	if len(c.Connection) != 1 || c.Connection[0].Label != "Cache" || c.Connection[0].Template != "responses are cached in Redis" {
		t.Errorf("connection = %+v", c.Connection)
	}
}

func TestLiteLLMEnvWithANonDefaultProxyPortKeepsThePort(t *testing.T) {
	s := byName(t, "litellm")
	v := s.Defaults()
	v.Expose(s.Routes(), "app", 8080)
	got, err := Render(s.Env[1].Template, v)
	if err != nil || got != "http://litellm.app.localhost:8080/v1" {
		t.Errorf("OPENAI_BASE_URL = %q, %v; want http://litellm.app.localhost:8080/v1", got, err)
	}
}
