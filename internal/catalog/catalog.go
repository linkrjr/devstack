// Package catalog is the built-in list of services devstack can run.
// It is plain data: later commands read it, nothing here talks to Docker.
package catalog

import (
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"golang.org/x/crypto/bcrypt"
)

// Service is one selectable catalog entry. It may run several containers
// (elk), all sharing one Version.
type Service struct {
	Name        string
	Description string
	// Icon is the service's icon on the dashboard: a Homepage icon name,
	// from dashboard-icons (postgres.png) or Simple Icons (si-elastic),
	// or else a Material Design one (mdi-...).
	Icon string
	// Group, when set, lists the service under that heading in the checklist
	// instead of among the plain services.
	Group       string
	Version     string
	Credentials []Credential
	Containers  []Container
	Connection  []Detail
	Env         []EnvVar
	// Models are the default model names; only services that pull models
	// (ollama) set them, and the project config's `models` key replaces them.
	Models []string
	// Replica is non-nil when the service can optionally run as a writer
	// plus one read-only reader.
	Replica *Replica
	// Host is non-nil when the service can run on the host instead of in a
	// container (ollama).
	Host *HostMode
	// InternalPorts maps a port name to the port other containers on the
	// stack network must use when it differs from the port's container
	// port (kafka advertises localhost to the host, so the network gets its
	// own listener).
	InternalPorts map[string]int
	// Cloud is the cloud a floci service emulates (see Floci); empty for
	// every other service.
	Cloud string
	// Regions are the regions floci runs, one container each.
	Regions []string
	// Databases are where the service can keep its data, the first (its own
	// embedded store) being the default; empty when there is no choice.
	Databases []Database
	// Cache is non-nil when the service can optionally cache its responses in
	// another service (litellm in redis).
	Cache *CacheMode
	// Traces is non-nil when the service sends OpenTelemetry traces to another
	// service whenever that one is in the stack (litellm to lgtm).
	Traces *TraceMode
	// Queue is non-nil when the service can optionally run workers (n8n).
	Queue *QueueMode
	// Mail is non-nil when the service sends its own email to another service
	// whenever that one is in the stack (n8n to mailpit).
	Mail *MailMode
}

// FallbackIcon is the dashboard icon of a service that has none.
const FallbackIcon = "mdi-docker"

// MailMode describes where a service sends its email.
type MailMode struct {
	// Service names the catalog service that catches it; the service sends
	// it when it is created while that one is being started or running.
	Service string
	// Env is added to the service's first container.
	Env []EnvVar
	// Connection is added to the service's connection details while sending.
	Connection []Detail
}

// QueueMode describes a service's optional queue mode: the first container
// serves and queues work, and one or more worker containers run it.
type QueueMode struct {
	// Label is the checklist's sub-option text.
	Label string
	// Database is the service's Databases entry that queue mode needs.
	Database string
	// Service names the catalog service that holds the job queue; it must be
	// running or be started with the service.
	Service string
	// MaxWorkers is the most workers the service can run.
	MaxWorkers int
	// Env is added to the first container and to every worker.
	Env []EnvVar
	// MainEnv is added to the first container only.
	MainEnv []EnvVar
	// Worker is the template of a worker, named by WorkerName.
	Worker Container
}

// WorkerName is the name of the i-th worker, counting from 1.
func (q QueueMode) WorkerName(i int) string { return q.Worker.Name + "-" + strconv.Itoa(i) }

// TraceMode describes where a service sends its traces.
type TraceMode struct {
	// Service names the catalog service that receives them; the service sends
	// them when it is created while that one is being started or running.
	Service string
	// Connection is added to the service's connection details while tracing.
	Connection []Detail
}

// CacheMode describes a service's optional response cache.
type CacheMode struct {
	// Label is the checklist's sub-option text.
	Label string
	// Service names the catalog service that holds the cache; it must be
	// running or be started with the service.
	Service string
	// Connection is added to the service's connection details while caching.
	Connection []Detail
}

// Database is one place a service can keep its data.
type Database struct {
	// Name is the value of the project config's `database` key.
	Name string
	// Label is the checklist's sub-option text.
	Label string
	// Service names the catalog service that holds the data, which then
	// runs in the same stack; empty for a store of the service's own.
	// Templates reach it on the stack network through {{.DB.<key>}}.
	Service string
	// Env is added to the service's first container.
	Env []EnvVar
	// Setup are one-shot containers that prepare the database; the first
	// container starts once all of them have finished.
	Setup []Container
	// Connection is added to the service's connection details.
	Connection []Detail
}

// HostMode describes a service running on the host: it starts no container,
// its Connection and Env replace Service.Connection and Service.Env, and
// Ports are the host ports it is reached on.
type HostMode struct {
	Ports      []Port
	Connection []Detail
	Env        []EnvVar
}

// Replica describes a service's optional replication. The service's first
// container is the writer; with replication on, it runs with WriterEntrypoint
// next to Reader. The Reader's ports are the service's reader ports (named
// "reader"), always part of Ports so they can be overridden and listed.
type Replica struct {
	WriterEntrypoint []string
	Reader           Container
	// Connection replaces Service.Connection and Env is added to Service.Env
	// while replicating.
	Connection []Detail
	Env        []EnvVar
}

// Container is one image the service runs. Its tag is Service.Version + TagSuffix.
type Container struct {
	Name      string
	Image     string
	TagSuffix string
	// Tag pins the image tag, for a companion container whose version is not
	// the service's own; it replaces the version and TagSuffix.
	Tag   string
	Ports []Port
	// HealthCheck is a compose-style test, e.g. {"CMD", "redis-cli", "ping"}.
	HealthCheck []string
	// Env is the container environment; templates use the Values placeholders.
	Env []EnvVar
	// Volume is the in-container path kept in a named volume so data
	// survives down/up. Empty means the container keeps no data.
	Volume string
	// Entrypoint overrides the image entrypoint (and so drops its default command).
	Entrypoint []string
	// DependsOn names containers of the same service that must be healthy first.
	DependsOn []string
	// Role is "writer" or "reader" for the containers of a replicating
	// service, empty otherwise.
	Role string
	// Routes are the HTTP ports reached through the shared proxy by
	// hostname; they publish no host port.
	Routes []Route
	// VolumeName names the data volume; empty means "<Name>-data".
	VolumeName string
	// DockerSocket mounts the host's Docker socket, for emulators that start
	// containers of their own.
	DockerSocket bool
	// OneShot containers run to completion instead of staying up; exiting
	// with status 0 counts as healthy. Containers that depend on one start
	// once it has finished.
	OneShot bool
	// VersionOf names the service whose version (in the stack, else its
	// default) tags the image, when it is not the container's own service.
	VersionOf string
	// Build, when set, makes Image a local name that devstack builds from an
	// official image the first time it is needed, instead of pulling it.
	Build *Build
}

// Build derives a local image from an official one: its Dockerfile is
// FROM <From>:<version> followed by Steps, one Dockerfile instruction each.
type Build struct {
	From  string
	Steps []string
}

// Route is an HTTP port the shared proxy serves at
// http://<Sub>.<project>.localhost (and any name under it). Templates reach it
// by Key: {{index .URL "<key>"}} is its base URL, {{index .Addr "<key>"}} its host:port.
type Route struct {
	Key  string
	Sub  string
	Port int
	// H2C makes the proxy talk cleartext HTTP/2 to the container, which
	// gRPC needs.
	H2C bool
	// LocalHost makes the proxy pass requests for the hostname itself (not
	// names under it) on as Host: localhost, with no X-Forwarded-Host.
	LocalHost bool
}

// HostName is the hostname the proxy serves sub of project at.
func HostName(sub, project string) string { return sub + "." + project + ".localhost" }

// Port is a named port. Host is the default host port; project config
// overrides it by Name.
type Port struct {
	Name      string
	Container int
	Host      int
}

// Credential is a named default credential, overridable per project.
type Credential struct {
	Name  string
	Value string
}

// Detail is one line of connection info shown by up and status. Template
// uses the placeholders documented on Values.
type Detail struct {
	Label    string
	Template string
}

// EnvVar is one KEY=VALUE pair, printed by env or set in a container.
// Template uses the same placeholders as Detail.
type EnvVar struct {
	Key      string
	Template string
}

// Ref is the image reference for the given service version.
func (c Container) Ref(version string) string {
	if c.Tag != "" {
		return c.Image + ":" + c.Tag
	}
	return c.Image + ":" + version + c.TagSuffix
}

// Values feeds Detail and EnvVar templates: {{.Host}}, {{.Port.<name>}},
// {{.Cred.<name>}}, {{.Models}}, {{.Project}}, once Expose has run,
// {{.URL.<route>}} and {{.Addr.<route>}} and, for container env only,
// {{.DB.<key>}}.
type Values struct {
	Host   string
	Port   map[string]int
	Cred   map[string]string
	Models []string
	// Routed are the model names an AI gateway (litellm) routes, which depend
	// on the other services of the stack; unlike Models nothing pulls them.
	Routed []string
	// Project names the project in proxy hostnames.
	Project string
	// URL and Addr are each route's base URL and host:port through the proxy.
	URL  map[string]string
	Addr map[string]string
	// DB is the database service's credentials plus "host" and "port", as
	// reached on the stack network (see Database.Service).
	DB map[string]string
}

// Defaults returns the service's default ports and credentials.
func (s Service) Defaults() Values {
	v := Values{Host: "localhost", Port: map[string]int{}, Cred: map[string]string{}, Models: slices.Clone(s.Models)}
	for _, p := range s.Ports() {
		v.Port[p.Name] = p.Host
	}
	for _, c := range s.Credentials {
		v.Cred[c.Name] = c.Value
	}
	return v
}

// Expose sets Project, URL and Addr for routes served by the proxy on
// proxyPort. A port of 80 is left out of URLs.
func (v *Values) Expose(routes []Route, project string, proxyPort int) {
	v.Project, v.URL, v.Addr = project, map[string]string{}, map[string]string{}
	for _, r := range routes {
		host := HostName(r.Sub, project)
		v.URL[r.Key] = "http://" + host
		if proxyPort != 80 {
			v.URL[r.Key] += ":" + strconv.Itoa(proxyPort)
		}
		v.Addr[r.Key] = host + ":" + strconv.Itoa(proxyPort)
	}
}

// Routes returns the routes of every container of the service, the
// reader's included.
func (s Service) Routes() []Route {
	var out []Route
	for _, c := range s.Containers {
		out = append(out, c.Routes...)
	}
	return out
}

// funcs are available to templates; userinfo percent-escapes credentials
// so they stay valid inside a URL, json renders a string as a JSON string literal,
// join joins a string list, query escapes a URL query value, bcrypt hashes a
// password (a new salt each time).
var funcs = template.FuncMap{
	"bcrypt": func(s string) (string, error) {
		b, err := bcrypt.GenerateFromPassword([]byte(s), bcrypt.DefaultCost)
		return string(b), err
	},
	"join":     strings.Join,
	"json":     func(s string) (string, error) { b, err := json.Marshal(s); return string(b), err },
	"query":    url.QueryEscape,
	"userinfo": func(user, pass string) string { return url.UserPassword(user, pass).String() },
}

// Render expands a Detail or EnvVar template; unknown names are errors.
func Render(tmpl string, v Values) (string, error) {
	t, err := template.New("").Option("missingkey=error").Funcs(funcs).Parse(tmpl)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := t.Execute(&b, v); err != nil {
		return "", err
	}
	return b.String(), nil
}

var portRef = regexp.MustCompile(`\.Port\.(\w+)`)

// RenderInNetwork renders e for a container on the stack network: the host
// is the name of the container that owns the port the template uses (the
// service's first container when it uses none) and ports are container
// ports, or InternalPorts where the service names one. Routes keep their
// hostnames, which the proxy answers on the network on port 80.
func (s Service) RenderInNetwork(e EnvVar, v Values) (string, error) {
	v.Expose(s.Routes(), v.Project, 80)
	host, ports := s.Containers[0].Name, map[string]int{}
	owner := ""
	if m := portRef.FindStringSubmatch(e.Template); m != nil {
		owner = m[1]
	}
	for _, c := range s.Active(true) {
		for _, p := range c.Ports {
			ports[p.Name] = p.Container
			if internal, ok := s.InternalPorts[p.Name]; ok {
				ports[p.Name] = internal
			}
			if p.Name == owner {
				host = c.Name
			}
		}
	}
	v.Host, v.Port = host, ports
	return Render(e.Template, v)
}

// Ports returns every port of every container, in container order, the
// reader's included.
func (s Service) Ports() []Port {
	var out []Port
	for _, c := range s.Containers {
		out = append(out, c.Ports...)
	}
	if s.Replica != nil {
		out = append(out, s.Replica.Reader.Ports...)
	}
	if s.Host != nil {
		out = append(out, s.Host.Ports...)
	}
	return out
}

// Active returns the containers to run: Containers, or with replication
// the writer (the first container, given WriterEntrypoint) and the reader.
func (s Service) Active(replica bool) []Container {
	if !replica || s.Replica == nil {
		return s.Containers
	}
	writer := s.Containers[0]
	writer.Entrypoint, writer.Role = s.Replica.WriterEntrypoint, "writer"
	reader := s.Replica.Reader
	reader.Role = "reader"
	return append([]Container{writer}, reader)
}

// Every returns every container the service can run, whatever its options,
// once per name.
func (s Service) Every() []Container {
	out := s.Active(true)
	if s.Queue != nil {
		for i := 1; i <= s.Queue.MaxWorkers; i++ {
			w := s.Queue.Worker
			w.Name = s.Queue.WorkerName(i)
			out = append(out, w)
		}
	}
	for _, d := range s.Databases {
		for _, c := range d.Setup {
			if !slices.ContainsFunc(out, func(o Container) bool { return o.Name == c.Name }) {
				out = append(out, c)
			}
		}
	}
	return out
}

// Database returns the named entry of Databases; "" is the default.
func (s Service) Database(name string) (Database, bool) {
	for _, d := range s.Databases {
		if name == "" || d.Name == name {
			return d, true
		}
	}
	return Database{}, false
}

// createDatabase is a one-shot container that creates the database db on
// the stack's postgres unless it exists.
func createDatabase(db string) Container {
	return Container{
		Name: db + "-db", Image: "postgres", VersionOf: "postgres", OneShot: true,
		Env: []EnvVar{
			{"PGHOST", "{{.DB.host}}"},
			{"PGPORT", "{{.DB.port}}"},
			{"PGUSER", "{{.DB.user}}"},
			{"PGPASSWORD", "{{.DB.password}}"},
			{"PGDATABASE", "{{.DB.database}}"},
		},
		Entrypoint: []string{"/bin/sh", "-c", `psql -tAc "SELECT 1 FROM pg_database WHERE datname = '` + db + `'" | grep -q 1 || psql -c 'CREATE DATABASE "` + db + `"'`},
		DependsOn:  []string{"postgres"},
	}
}

// ConnectionDetails returns the connection lines for the chosen mode.
func (s Service) ConnectionDetails(replica bool) []Detail {
	if replica && s.Replica != nil {
		return s.Replica.Connection
	}
	return s.Connection
}

// EnvVars returns the env vars for the chosen mode.
func (s Service) EnvVars(replica bool) []EnvVar {
	if replica && s.Replica != nil {
		return append(slices.Clone(s.Env), s.Replica.Env...)
	}
	return s.Env
}

// openfgaPostgres points OpenFGA, and its migration, at the stack's postgres.
var openfgaPostgres = []EnvVar{
	{"OPENFGA_DATASTORE_ENGINE", "postgres"},
	{"OPENFGA_DATASTORE_URI", "postgres://{{userinfo .DB.user .DB.password}}@{{.DB.host}}:{{.DB.port}}/openfga?sslmode=disable"},
}

// openfgaSQLite points OpenFGA, and its migration, at a SQLite file in its
// data volume.
var openfgaSQLite = []EnvVar{
	{"OPENFGA_DATASTORE_ENGINE", "sqlite"},
	{"OPENFGA_DATASTORE_URI", "file:/home/nonroot/openfga.db"},
}

// openfgaMigrate is a one-shot container that brings the datastore that env
// names up to OpenFGA's schema.
func openfgaMigrate(env []EnvVar, dependsOn ...string) Container {
	return Container{
		Name: "openfga-migrate", Image: "openfga/openfga", OneShot: true,
		Env: env, Entrypoint: []string{"/openfga", "migrate"}, DependsOn: dependsOn,
		// Shares openfga's volume, where the SQLite file lives.
		Volume: "/home/nonroot", VolumeName: "openfga-data",
	}
}

// supersetConfig is written to superset_config.py before every Superset
// command, since these settings cannot be set by environment variables. It
// trusts the proxy's forwarded headers, without X-Forwarded-Port: the proxy
// reports its in-container port 80 there, while the Host header it forwards
// carries the real port. Superset's MySQL engine imports MySQLdb to type
// result columns whatever the driver, so pymysql stands in for it.
const supersetConfig = `cat > /tmp/superset_config.py <<'PY'
import os
SECRET_KEY = os.environ["SUPERSET_SECRET_KEY"]
SQLALCHEMY_DATABASE_URI = os.environ["SUPERSET_DATABASE_URI"]
ENABLE_PROXY_FIX = True
PROXY_FIX_CONFIG = {"x_for": 1, "x_proto": 1, "x_host": 1, "x_port": 0, "x_prefix": 0}
TALISMAN_ENABLED = False
import pymysql
pymysql.install_as_MySQLdb()
PY
`

// supersetShell runs script after writing supersetConfig.
func supersetShell(script string) []string {
	return []string{"/bin/bash", "-c", supersetConfig + script}
}

// supersetImage is the local image the web and init containers run: the
// official one plus the MySQL and postgres drivers it ships without, installed
// into the virtualenv Superset runs from. pymysql is pure Python, so no compiler
// is needed; its SQLAlchemy URLs use the mysql+pymysql:// scheme.
const supersetImage = "devstack/superset"

var supersetBuild = &Build{From: "apache/superset", Steps: []string{
	"USER root",
	"RUN uv pip install --python /app/.venv/bin/python pymysql psycopg2-binary",
	"USER superset",
}}

// supersetCommon is the environment every Superset container shares. The
// secret key is a fixed devstack value, not a credential.
var supersetCommon = []EnvVar{
	{"SUPERSET_CONFIG_PATH", "/tmp/superset_config.py"},
	{"SUPERSET_SECRET_KEY", "devstack-superset-secret-key-not-for-production"},
}

// supersetSQLite keeps Superset's metadata in a SQLite file in its data volume.
var supersetSQLite = []EnvVar{
	{"SUPERSET_DATABASE_URI", "sqlite:////app/superset_home/superset.db"},
}

// supersetPostgres keeps Superset's metadata in a database on the stack's postgres.
var supersetPostgres = []EnvVar{
	{"SUPERSET_DATABASE_URI", "postgresql+psycopg2://{{userinfo .DB.user .DB.password}}@{{.DB.host}}:{{.DB.port}}/superset"},
}

// supersetInit is a one-shot container that migrates the metadata database,
// syncs Superset's roles and creates the admin when it does not exist yet
// (creating an existing one is reported but exits 0).
func supersetInit(dbEnv []EnvVar, dependsOn ...string) Container {
	return Container{
		Name: "superset-init", Image: supersetImage, Build: supersetBuild, OneShot: true,
		Env: append(append(slices.Clone(supersetCommon), dbEnv...),
			EnvVar{"SUPERSET_ADMIN_USER", "{{.Cred.user}}"},
			EnvVar{"SUPERSET_ADMIN_PASSWORD", "{{.Cred.password}}"}),
		Entrypoint: supersetShell(`set -e
superset db upgrade
superset fab create-admin --username "$SUPERSET_ADMIN_USER" --password "$SUPERSET_ADMIN_PASSWORD" --firstname Superset --lastname Admin --email admin@superset.localhost
superset init
`),
		DependsOn: dependsOn,
		// Shares superset's volume, where the SQLite file lives.
		Volume: "/app/superset_home", VolumeName: "superset-data",
	}
}

// LiteLLMConfigEnv is the environment variable that carries the LiteLLM proxy
// config devstack generates when it creates the container (see
// stack.liteLLMConfig); the container's entrypoint writes it to a file.
const LiteLLMConfigEnv = "DEVSTACK_LITELLM_CONFIG"

// liteLLMConfigPath is where the entrypoint writes that config.
const liteLLMConfigPath = "/tmp/devstack-litellm.yaml"

// n8nCommon is the environment every n8n container shares. The encryption key
// is a fixed devstack value, not a credential, so credentials saved in n8n stay
// readable across down and up.
var n8nCommon = []EnvVar{
	{"N8N_ENCRYPTION_KEY", "devstack-n8n-encryption-key-not-for-production"},
	{"N8N_DIAGNOSTICS_ENABLED", "false"},
	{"N8N_VERSION_NOTIFICATIONS_ENABLED", "false"},
	{"N8N_PERSONALIZATION_ENABLED", "false"},
}

// activepiecesCommon is the environment every Activepieces container shares.
// The encryption key (32 raw bytes, as Activepieces uses it for AES-256) and the
// JWT secret are fixed devstack values, not credentials, so connections saved in
// Activepieces stay readable and browser sessions stay valid across down and up.
var activepiecesCommon = []EnvVar{
	{"AP_ENCRYPTION_KEY", "devstackactivepiecesencryptkey32"},
	{"AP_JWT_SECRET", "devstack-activepieces-jwt-secret-not-for-production"},
	{"AP_TELEMETRY_ENABLED", "false"},
}

// All returns the built-in services in display order. Health checks are
// the literal commands run inside the container, so the compose writer
// must escape any "$".
func All() []Service {
	return []Service{
		Floci("aws", nil, false),
		{
			Name:        "postgres",
			Icon:        "postgres.png",
			Description: "PostgreSQL relational database",
			Version:     "18",
			Credentials: []Credential{{"user", "postgres"}, {"password", "postgres"}, {"database", "postgres"}},
			Containers: []Container{{
				Name: "postgres", Image: "postgres",
				Ports:       []Port{{"postgres", 5432, 5432}},
				HealthCheck: []string{"CMD-SHELL", `pg_isready -U "$POSTGRES_USER" -d "$POSTGRES_DB"`},
				Env: []EnvVar{
					{"POSTGRES_USER", "{{.Cred.user}}"},
					{"POSTGRES_PASSWORD", "{{.Cred.password}}"},
					{"POSTGRES_DB", "{{.Cred.database}}"},
				},
				Volume: "/var/lib/postgresql",
			}},
			Connection: []Detail{
				{"URL", "postgres://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.postgres}}/{{.Cred.database}}"},
			},
			Env: []EnvVar{
				{"DATABASE_URL", "postgres://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.postgres}}/{{.Cred.database}}"},
			},
			Replica: &Replica{
				// The image's pg_hba.conf has no rule for replication connections, so
				// the writer gets its own that adds one.
				WriterEntrypoint: []string{"/bin/sh", "-c", `printf 'local all all trust\nhost all all all scram-sha-256\nhost replication all all scram-sha-256\n' > /tmp/pg_hba.conf ` +
					`&& exec docker-entrypoint.sh postgres -c hba_file=/tmp/pg_hba.conf`},
				Reader: Container{
					Name: "postgres-reader", Image: "postgres",
					Ports: []Port{{"reader", 5432, 5433}},
					// Healthy only while streaming from the writer.
					HealthCheck: []string{"CMD-SHELL", `test "$(psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -tAc "select pg_is_in_recovery() and exists(select 1 from pg_stat_wal_receiver where status = 'streaming')")" = t`},
					Env: []EnvVar{
						{"POSTGRES_USER", "{{.Cred.user}}"},
						{"POSTGRES_PASSWORD", "{{.Cred.password}}"},
						{"POSTGRES_DB", "{{.Cred.database}}"},
					},
					Volume: "/var/lib/postgresql",
					// Clones the writer on first start (retrying until it accepts
					// connections), then starts as its standby. standby.signal, written
					// last by -R, marks a finished clone and keeps the reader read-only;
					// anything less is a partial copy and is wiped before cloning.
					Entrypoint: []string{"/bin/sh", "-c", `mkdir -p "$PGDATA" && chown postgres:postgres "$PGDATA" && chmod 700 "$PGDATA" ` +
						`&& if [ ! -e "$PGDATA/standby.signal" ]; then ` +
						`until rm -rf "$PGDATA"/* && PGPASSWORD="$POSTGRES_PASSWORD" gosu postgres pg_basebackup -h postgres -U "$POSTGRES_USER" -D "$PGDATA" -R -X stream; do ` +
						`sleep 1; done; fi ` +
						`&& exec docker-entrypoint.sh postgres`},
					DependsOn: []string{"postgres"},
				},
				Connection: []Detail{
					{"Writer URL", "postgres://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.postgres}}/{{.Cred.database}}"},
					{"Reader URL", "postgres://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.reader}}/{{.Cred.database}}"},
				},
				Env: []EnvVar{
					{"DATABASE_READER_URL", "postgres://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.reader}}/{{.Cred.database}}"},
				},
			},
		},
		{
			Name:        "mysql",
			Icon:        "mysql.png",
			Description: "MySQL relational database",
			Version:     "8.4",
			Credentials: []Credential{{"user", "root"}, {"password", "mysql"}, {"database", "devstack"}},
			Containers: []Container{{
				Name: "mysql", Image: "mysql",
				Ports: []Port{{"mysql", 3306, 3306}},
				// Over TCP, so it fails during the image's temporary socket-only init server.
				HealthCheck: []string{"CMD-SHELL", `MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -h127.0.0.1 -uroot -D"$MYSQL_DATABASE" -e 'SELECT 1'`},
				Env: []EnvVar{
					{"MYSQL_ROOT_PASSWORD", "{{.Cred.password}}"},
					{"MYSQL_DATABASE", "{{.Cred.database}}"},
				},
				Volume: "/var/lib/mysql",
			}},
			Connection: []Detail{
				{"URL", "mysql://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.mysql}}/{{.Cred.database}}"},
			},
			Env: []EnvVar{
				{"MYSQL_URL", "mysql://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.mysql}}/{{.Cred.database}}"},
			},
			Replica: &Replica{
				// Replication needs a server id and GTIDs; binary logging is on by default.
				WriterEntrypoint: []string{"docker-entrypoint.sh", "mysqld", "--server-id=1", "--gtid-mode=ON", "--enforce-gtid-consistency=ON"},
				Reader: Container{
					Name: "mysql-reader", Image: "mysql",
					Ports: []Port{{"reader", 3306, 3307}},
					// Healthy only while read-only and with both replication threads running.
					HealthCheck: []string{"CMD-SHELL", `test "$(MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -h127.0.0.1 -uroot -N -e "SELECT @@super_read_only ` +
						`AND (SELECT COUNT(*) FROM performance_schema.replication_connection_status WHERE SERVICE_STATE = 'ON') = 1 ` +
						`AND (SELECT COUNT(*) FROM performance_schema.replication_applier_status WHERE SERVICE_STATE = 'ON') = 1")" = 1`},
					// No MYSQL_DATABASE: the reader gets the database from the writer (the
					// copy, or the binary log for a fresh writer), and creating it here too
					// would make that statement fail.
					Env:    []EnvVar{{"MYSQL_ROOT_PASSWORD", "{{.Cred.password}}"}},
					Volume: "/var/lib/mysql",
					// In the background, once the servers are up: creates a replication
					// account on the writer (not root; its password is derived from root's so
					// it follows the user's setting), copies the writer's databases the first
					// time (the writer's history before GTIDs was turned on is not in its
					// log; a failed copy is reported on stderr and retried), and points the
					// reader at the writer. Everything is redone on every start and
					// idempotent, so an interrupted start is simply redone.
					// The reader is made read-only only at the end because the image's
					// first-start setup and the copy write. The relay log has a fixed name
					// because the default follows the container's hostname, which a
					// down/up changes.
					Entrypoint: []string{"/bin/sh", "-c", `P=$(printf %s "$MYSQL_ROOT_PASSWORD" | sha256sum | cut -c1-32)
(export MYSQL_PWD="$MYSQL_ROOT_PASSWORD"
until mysql -hmysql -uroot -e "CREATE USER IF NOT EXISTS 'devstack_repl'@'%' IDENTIFIED BY '$P'; GRANT REPLICATION SLAVE ON *.* TO 'devstack_repl'@'%'"; do sleep 1; done
until C=$(mysql -h127.0.0.1 -uroot -N -e "SELECT COUNT(*) FROM performance_schema.replication_connection_configuration"); do sleep 1; done
if [ "$C" = 0 ]; then
  until DBS=$(mysql -hmysql -uroot -N -r -e "SELECT schema_name FROM information_schema.schemata WHERE schema_name NOT IN ('mysql','sys','information_schema','performance_schema')"); do sleep 1; done
  if [ -n "$DBS" ]; then
    IFS='
'; set -f
    until F=$(mktemp) && mysqldump -hmysql -uroot --single-transaction --routines --events --set-gtid-purged=ON --databases -- $DBS > "$F" &&
      mysql -h127.0.0.1 -uroot -e "SET GLOBAL super_read_only = OFF; SET GLOBAL read_only = OFF; RESET BINARY LOGS AND GTIDS" && mysql -h127.0.0.1 -uroot < "$F"; do rm -f "$F"; echo "devstack: copying the writer's databases failed, trying again" >&2; sleep 1; done
    rm -f "$F"
  fi
fi
until mysql -h127.0.0.1 -uroot -e "SET PERSIST super_read_only = ON; STOP REPLICA; CHANGE REPLICATION SOURCE TO SOURCE_HOST='mysql', SOURCE_USER='devstack_repl', SOURCE_PASSWORD='$P', SOURCE_AUTO_POSITION=1, GET_SOURCE_PUBLIC_KEY=1; START REPLICA"; do sleep 1; done) &
exec docker-entrypoint.sh mysqld --server-id=2 --gtid-mode=ON --enforce-gtid-consistency=ON --relay-log=mysql-reader-relay-bin`},
					DependsOn: []string{"mysql"},
				},
				Connection: []Detail{
					{"Writer URL", "mysql://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.mysql}}/{{.Cred.database}}"},
					{"Reader URL", "mysql://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.reader}}/{{.Cred.database}}"},
				},
				Env: []EnvVar{
					{"MYSQL_READER_URL", "mysql://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.reader}}/{{.Cred.database}}"},
				},
			},
		},
		{
			Name:        "mongodb",
			Icon:        "mongodb.png",
			Description: "MongoDB document database, single node",
			Version:     "8",
			Credentials: []Credential{{"user", "root"}, {"password", "mongo"}},
			Containers: []Container{{
				Name: "mongodb", Image: "mongo",
				Ports: []Port{{"mongodb", 27017, 27017}},
				// Connects by hostname, not localhost: during first-run init the image
				// runs a temporary server bound to localhost only, which must not count as ready.
				HealthCheck: []string{"CMD-SHELL", `mongosh --quiet --host "$(hostname)" -u "$MONGO_INITDB_ROOT_USERNAME" -p "$MONGO_INITDB_ROOT_PASSWORD" ` +
					`--authenticationDatabase admin --eval "db.adminCommand({ping: 1}).ok" | grep -q 1`},
				Env: []EnvVar{
					{"MONGO_INITDB_ROOT_USERNAME", "{{.Cred.user}}"},
					{"MONGO_INITDB_ROOT_PASSWORD", "{{.Cred.password}}"},
				},
				Volume: "/data/db",
			}},
			Connection: []Detail{
				{"URL", "mongodb://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.mongodb}}/?authSource=admin"},
			},
			Env: []EnvVar{
				{"MONGODB_URL", "mongodb://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.mongodb}}/?authSource=admin"},
			},
		},
		{
			Name:        "redis",
			Icon:        "redis.png",
			Description: "Redis in-memory key-value store",
			Version:     "8",
			Containers: []Container{{
				Name: "redis", Image: "redis",
				Ports:       []Port{{"redis", 6379, 6379}},
				HealthCheck: []string{"CMD", "redis-cli", "ping"},
				Volume:      "/data",
			}},
			Connection: []Detail{{"URL", "redis://{{.Host}}:{{.Port.redis}}"}},
			Env:        []EnvVar{{"REDIS_URL", "redis://{{.Host}}:{{.Port.redis}}"}},
		},
		{
			Name:        "rabbitmq",
			Icon:        "rabbitmq.png",
			Description: "RabbitMQ message broker with management web UI",
			Version:     "4",
			Credentials: []Credential{{"user", "guest"}, {"password", "guest"}},
			Containers: []Container{{
				Name: "rabbitmq", Image: "rabbitmq", TagSuffix: "-management",
				Ports:       []Port{{"amqp", 5672, 5672}},
				Routes:      []Route{{Key: "ui", Sub: "rabbitmq", Port: 15672}},
				HealthCheck: []string{"CMD", "rabbitmq-diagnostics", "-q", "ping"},
				Env: []EnvVar{
					{"RABBITMQ_DEFAULT_USER", "{{.Cred.user}}"},
					{"RABBITMQ_DEFAULT_PASS", "{{.Cred.password}}"},
					// The data dir is named after the node, which defaults to the
					// container hostname and changes on every recreate.
					{"RABBITMQ_NODENAME", "rabbit@localhost"},
				},
				Volume: "/var/lib/rabbitmq",
			}},
			Connection: []Detail{
				{"AMQP", "amqp://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.amqp}}/"},
				{"Web UI", "{{.URL.ui}} ({{.Cred.user}} / {{.Cred.password}})"},
			},
			Env: []EnvVar{
				{"RABBITMQ_URL", "amqp://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.amqp}}/"},
			},
		},
		{
			Name:        "mailpit",
			Icon:        "mailpit.png",
			Description: "SMTP catcher with a web UI to read caught mail",
			Version:     "v1",
			Containers: []Container{{
				Name: "mailpit", Image: "axllent/mailpit",
				Ports:       []Port{{"smtp", 1025, 1025}},
				Routes:      []Route{{Key: "ui", Sub: "mailpit", Port: 8025}},
				HealthCheck: []string{"CMD", "/mailpit", "readyz"},
				Env:         []EnvVar{{"MP_DATABASE", "/data/mailpit.db"}},
				Volume:      "/data",
			}},
			Connection: []Detail{
				{"SMTP", "{{.Host}}:{{.Port.smtp}}"},
				{"Web UI", "{{.URL.ui}}"},
			},
			Env: []EnvVar{
				{"SMTP_HOST", "{{.Host}}"},
				{"SMTP_PORT", "{{.Port.smtp}}"},
			},
		},
		{
			Name:        "elk",
			Icon:        "elasticsearch.png",
			Description: "Elasticsearch, Logstash and Kibana as one stack",
			Version:     "8.19.23",
			Credentials: []Credential{{"user", "elastic"}, {"password", "changeme"}},
			Containers: []Container{
				{
					Name: "elasticsearch", Image: "docker.elastic.co/elasticsearch/elasticsearch",
					Routes:      []Route{{Key: "elasticsearch", Sub: "elasticsearch", Port: 9200}},
					HealthCheck: []string{"CMD-SHELL", `curl -fs -u "elastic:$ELASTIC_PASSWORD" http://localhost:9200/_cluster/health`},
					Env: []EnvVar{
						{"discovery.type", "single-node"},
						{"xpack.security.http.ssl.enabled", "false"},
						{"ES_JAVA_OPTS", "-Xms512m -Xmx512m"},
						{"ELASTIC_PASSWORD", "{{.Cred.password}}"},
					},
					Volume: "/usr/share/elasticsearch/data",
				},
				{
					Name: "logstash", Image: "docker.elastic.co/logstash/logstash",
					Ports:       []Port{{"logstash", 5044, 5044}},
					HealthCheck: []string{"CMD-SHELL", "curl -fs http://localhost:9600"},
					Env: []EnvVar{
						{"LS_JAVA_OPTS", "-Xms256m -Xmx256m"},
						// Logstash substitutes ${ELASTIC_PASSWORD} itself, so the password needs no quoting here.
						{"CONFIG_STRING", `input { beats { port => 5044 } } ` +
							`output { elasticsearch { hosts => ["http://elasticsearch:9200"] user => "elastic" password => "${ELASTIC_PASSWORD}" } stdout { } }`},
						{"ELASTIC_PASSWORD", "{{.Cred.password}}"},
						// The image's monitoring sends to Elasticsearch without credentials and fills the logs with 401 errors.
						{"XPACK_MONITORING_ENABLED", "false"},
					},
					DependsOn: []string{"elasticsearch"},
				},
				{
					Name: "kibana", Image: "docker.elastic.co/kibana/kibana",
					Routes:      []Route{{Key: "kibana", Sub: "kibana", Port: 5601}},
					HealthCheck: []string{"CMD-SHELL", "curl -fs http://localhost:5601/api/status"},
					Env: []EnvVar{
						{"ELASTICSEARCH_HOSTS", "http://elasticsearch:9200"},
						{"ELASTICSEARCH_USERNAME", "kibana_system"},
						{"ELASTICSEARCH_PASSWORD", "{{.Cred.password}}"},
						{"ELASTIC_PASSWORD", "{{.Cred.password}}"},
						{"KIBANA_PASSWORD_JSON", "{{json .Cred.password}}"},
					},
					// Kibana refuses the built-in elastic superuser, so give kibana_system
					// the same password before starting.
					Entrypoint: []string{"/bin/sh", "-c", `curl -fs -u "elastic:$ELASTIC_PASSWORD" -H 'Content-Type: application/json' ` +
						`-X POST http://elasticsearch:9200/_security/user/kibana_system/_password -d "{\"password\":$KIBANA_PASSWORD_JSON}" ` +
						`&& exec /bin/tini -- /usr/local/bin/kibana-docker`},
					DependsOn: []string{"elasticsearch"},
				},
			},
			Connection: []Detail{
				{"Elasticsearch", "{{.URL.elasticsearch}} ({{.Cred.user}} / {{.Cred.password}})"},
				{"Logstash (beats)", "{{.Host}}:{{.Port.logstash}}"},
				{"Kibana", "{{.URL.kibana}} ({{.Cred.user}} / {{.Cred.password}})"},
			},
			Env: []EnvVar{
				{"ELASTICSEARCH_URL", "{{.URL.elasticsearch}}"},
				{"ELASTICSEARCH_USERNAME", "{{.Cred.user}}"},
				{"ELASTICSEARCH_PASSWORD", "{{.Cred.password}}"},
				{"LOGSTASH_HOST", "{{.Host}}:{{.Port.logstash}}"},
				{"KIBANA_URL", "{{.URL.kibana}}"},
			},
		},
		{
			Name:        "vault",
			Icon:        "vault.png",
			Description: "HashiCorp Vault in dev mode with a known root token",
			Version:     "1.21",
			Credentials: []Credential{{"token", "root"}},
			Containers: []Container{{
				Name: "vault", Image: "hashicorp/vault",
				Routes:      []Route{{Key: "api", Sub: "vault", Port: 8200}},
				HealthCheck: []string{"CMD-SHELL", "VAULT_ADDR=http://127.0.0.1:8200 vault status"},
				Env: []EnvVar{
					{"VAULT_DEV_ROOT_TOKEN_ID", "{{.Cred.token}}"},
					{"VAULT_DEV_LISTEN_ADDRESS", "0.0.0.0:8200"},
				},
			}},
			Connection: []Detail{
				{"Address", "{{.URL.api}}"},
				{"Root token", "{{.Cred.token}}"},
				{"Web UI", "{{.URL.api}}/ui"},
			},
			Env: []EnvVar{
				{"VAULT_ADDR", "{{.URL.api}}"},
				{"VAULT_TOKEN", "{{.Cred.token}}"},
			},
		},
		{
			Name:        "kafka",
			Icon:        "kafka.png",
			Description: "Apache Kafka single-node broker",
			Version:     "4.2.2",
			Containers: []Container{{
				Name: "kafka", Image: "apache/kafka",
				Ports:       []Port{{"broker", 9092, 9092}},
				HealthCheck: []string{"CMD-SHELL", "/opt/kafka/bin/kafka-broker-api-versions.sh --bootstrap-server localhost:9092"},
				// Setting any KAFKA_ variable replaces the image's default config, so
				// this is the whole single-node KRaft config.
				Env: []EnvVar{
					{"KAFKA_NODE_ID", "1"},
					{"KAFKA_PROCESS_ROLES", "broker,controller"},
					{"KAFKA_LISTENERS", "PLAINTEXT://:9092,INTERNAL://:19092,CONTROLLER://:9093"},
					// PLAINTEXT is for the host; INTERNAL is for containers on the stack network.
					{"KAFKA_ADVERTISED_LISTENERS", "PLAINTEXT://{{.Host}}:{{.Port.broker}},INTERNAL://kafka:19092"},
					{"KAFKA_CONTROLLER_LISTENER_NAMES", "CONTROLLER"},
					{"KAFKA_LISTENER_SECURITY_PROTOCOL_MAP", "CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT,INTERNAL:PLAINTEXT"},
					{"KAFKA_CONTROLLER_QUORUM_VOTERS", "1@localhost:9093"},
					{"KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR", "1"},
					{"KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR", "1"},
					{"KAFKA_TRANSACTION_STATE_LOG_MIN_ISR", "1"},
					{"KAFKA_GROUP_INITIAL_REBALANCE_DELAY_MS", "0"},
					{"KAFKA_LOG_DIRS", "/var/lib/kafka/data"},
				},
				Volume: "/var/lib/kafka/data",
			}},
			InternalPorts: map[string]int{"broker": 19092},
			Connection:    []Detail{{"Bootstrap server", "{{.Host}}:{{.Port.broker}}"}},
			Env:           []EnvVar{{"KAFKA_BROKERS", "{{.Host}}:{{.Port.broker}}"}},
		},
		{
			Name:        "forgejo",
			Icon:        "forgejo.png",
			Description: "Self-hosted git forge with web UI, git over HTTP and SSH",
			Version:     "17",
			Credentials: []Credential{{"user", "devstack"}, {"password", "devstack-admin"}},
			Containers: []Container{{
				Name: "forgejo", Image: "codeberg.org/forgejo/forgejo",
				Ports:  []Port{{"ssh", 22, 2222}},
				Routes: []Route{{Key: "http", Sub: "forgejo", Port: 3000}},
				// Healthy only once the admin user exists and can authenticate.
				HealthCheck: []string{"CMD-SHELL", `curl -fs -u "$ADMIN_USER:$ADMIN_PASSWORD" http://localhost:3000/api/v1/user`},
				Env: []EnvVar{
					{"FORGEJO__security__INSTALL_LOCK", "true"},
					{"FORGEJO__server__DOMAIN", "{{.Host}}"},
					{"FORGEJO__server__ROOT_URL", "{{.URL.http}}/"},
					{"FORGEJO__server__SSH_PORT", "{{.Port.ssh}}"},
					{"ADMIN_USER", "{{.Cred.user}}"},
					{"ADMIN_PASSWORD", "{{.Cred.password}}"},
				},
				Volume: "/data",
				// Creates the admin account in the background (retrying until the
				// server has initialised its database), then starts the image's usual init.
				Entrypoint: []string{"/bin/sh", "-c", `(until su-exec git forgejo admin user create --admin --username "$ADMIN_USER" ` +
					`--password "$ADMIN_PASSWORD" --email "$ADMIN_USER@localhost" --must-change-password=false >/dev/null 2>&1 ` +
					`|| curl -fs -u "$ADMIN_USER:$ADMIN_PASSWORD" http://localhost:3000/api/v1/user >/dev/null 2>&1; do sleep 2; done) & ` +
					`exec /usr/bin/entrypoint /usr/bin/s6-svscan /etc/s6`},
			}},
			Connection: []Detail{
				{"Web UI", "{{.URL.http}} ({{.Cred.user}} / {{.Cred.password}})"},
				{"Git over SSH", "ssh://git@{{.Host}}:{{.Port.ssh}}"},
			},
			Env: []EnvVar{
				{"FORGEJO_URL", "{{.URL.http}}"},
				{"FORGEJO_SSH_URL", "ssh://git@{{.Host}}:{{.Port.ssh}}"},
			},
		},
		{
			Name:        "ollama",
			Icon:        "ollama.png",
			Description: "Ollama local LLM server (CPU only) with models pulled on up",
			Version:     "0.40.13",
			Models:      []string{"llama3.2"},
			Containers: []Container{{
				Name: "ollama", Image: "ollama/ollama",
				Routes:      []Route{{Key: "api", Sub: "ollama", Port: 11434}},
				HealthCheck: []string{"CMD", "ollama", "list"},
				Volume:      "/root/.ollama",
			}},
			Connection: []Detail{
				{"API", "{{.URL.api}}"},
				{"Models", `{{join .Models ", "}}`},
			},
			Env: []EnvVar{{"OLLAMA_HOST", "{{.URL.api}}"}},
			Host: &HostMode{
				// The host Ollama's own port; a container Ollama is reached through the proxy.
				Ports: []Port{{"api", 11434, 11434}},
				Connection: []Detail{
					{"API (host)", "http://{{.Host}}:{{.Port.api}}"},
					{"API (containers)", "http://host.docker.internal:{{.Port.api}}"},
					{"Models", `{{join .Models ", "}}`},
				},
				Env: []EnvVar{{"OLLAMA_HOST", "http://{{.Host}}:{{.Port.api}}"}},
			},
		},
		{
			Name:        "keycloak",
			Icon:        "keycloak.png",
			Description: "Keycloak identity and access management (OIDC, SAML) in dev mode",
			Version:     "26.8",
			Credentials: []Credential{{"user", "admin"}, {"password", "admin"}},
			Containers: []Container{{
				Name: "keycloak", Image: "quay.io/keycloak/keycloak",
				Routes: []Route{{Key: "http", Sub: "keycloak", Port: 8080}},
				// The image has no curl, so bash asks the management port itself.
				HealthCheck: []string{"CMD-SHELL", `exec 3<>/dev/tcp/localhost/9000 && printf 'GET /health/ready HTTP/1.0\r\n\r\n' >&3 && head -n1 <&3 | grep -q ' 200 '`},
				Env: []EnvVar{
					// The admin account is created on the first start only.
					{"KC_BOOTSTRAP_ADMIN_USERNAME", "{{.Cred.user}}"},
					{"KC_BOOTSTRAP_ADMIN_PASSWORD", "{{.Cred.password}}"},
					{"KC_HEALTH_ENABLED", "true"},
					// Tokens name the host's URL as issuer, also when containers ask
					// through the proxy on port 80.
					{"KC_HOSTNAME", "{{.URL.http}}"},
					{"KC_HOSTNAME_BACKCHANNEL_DYNAMIC", "true"},
					{"KC_PROXY_HEADERS", "xforwarded"},
				},
				// Holds the H2 database.
				Volume:     "/opt/keycloak/data",
				Entrypoint: []string{"/opt/keycloak/bin/kc.sh", "start-dev"},
			}},
			Connection: []Detail{
				{"URL", "{{.URL.http}}"},
				{"Admin console", "{{.URL.http}}/admin ({{.Cred.user}} / {{.Cred.password}})"},
			},
			Env: []EnvVar{
				{"KEYCLOAK_URL", "{{.URL.http}}"},
				{"KEYCLOAK_ADMIN", "{{.Cred.user}}"},
				{"KEYCLOAK_ADMIN_PASSWORD", "{{.Cred.password}}"},
			},
			Databases: []Database{
				{Name: "h2", Label: "use the internal H2 database"},
				{
					Name: "postgres", Label: "use the PostgreSQL database", Service: "postgres",
					Env: []EnvVar{
						{"KC_DB", "postgres"},
						{"KC_DB_URL_HOST", "{{.DB.host}}"},
						{"KC_DB_URL_PORT", "{{.DB.port}}"},
						{"KC_DB_URL_DATABASE", "keycloak"},
						{"KC_DB_USERNAME", "{{.DB.user}}"},
						{"KC_DB_PASSWORD", "{{.DB.password}}"},
					},
					Setup: []Container{createDatabase("keycloak")},
				},
			},
		},
		{
			Name: "openfga",
			// Not in dashboard-icons or Simple Icons.
			Icon:        "mdi-shield-key",
			Description: "OpenFGA fine-grained authorization server, HTTP and gRPC APIs",
			Version:     "v1.22",
			Containers: []Container{{
				Name: "openfga", Image: "openfga/openfga",
				Routes: []Route{
					{Key: "api", Sub: "openfga", Port: 8080},
					{Key: "grpc", Sub: "openfga-grpc", Port: 8081, H2C: true},
				},
				HealthCheck: []string{"CMD", "/usr/local/bin/grpc_health_probe", "-addr=localhost:8081"},
				Env:         []EnvVar{{"OPENFGA_PLAYGROUND_ENABLED", "false"}},
				// The image's home directory, owned by its non-root user; holds the SQLite database.
				Volume:     "/home/nonroot",
				Entrypoint: []string{"/openfga", "run"},
			}},
			Connection: []Detail{
				{"HTTP API", "{{.URL.api}}"},
				{"gRPC API", "{{.Addr.grpc}}"},
			},
			Env: []EnvVar{
				{"FGA_API_URL", "{{.URL.api}}"},
				{"FGA_GRPC_ADDR", "{{.Addr.grpc}}"},
			},
			Databases: []Database{
				{
					Name: "sqlite", Label: "use the internal SQLite database",
					Env: openfgaSQLite, Setup: []Container{openfgaMigrate(openfgaSQLite)},
				},
				{
					Name: "postgres", Label: "use the PostgreSQL database", Service: "postgres",
					Env:   openfgaPostgres,
					Setup: []Container{createDatabase("openfga"), openfgaMigrate(openfgaPostgres, "openfga-db")},
				},
			},
		},
		{
			Name:        "nocodb",
			Icon:        "nocodb.png",
			Description: "NocoDB spreadsheet-style database UI with REST APIs",
			Version:     "2026.10.1",
			Credentials: []Credential{{"email", "admin@example.com"}, {"password", "Devstack-admin1"}},
			Containers: []Container{{
				Name: "nocodb", Image: "nocodb/nocodb",
				Routes:      []Route{{Key: "ui", Sub: "nocodb", Port: 8080}},
				HealthCheck: []string{"CMD", "wget", "-q", "-O", "/dev/null", "http://localhost:8080/api/v1/health"},
				Env: []EnvVar{
					// The super admin is created on the first start only.
					{"NC_ADMIN_EMAIL", "{{.Cred.email}}"},
					{"NC_ADMIN_PASSWORD", "{{.Cred.password}}"},
					{"NC_PUBLIC_URL", "{{.URL.ui}}"},
					{"NC_DISABLE_TELE", "true"},
				},
				// Holds the SQLite database.
				Volume: "/usr/app/data",
			}},
			Connection: []Detail{
				{"Web UI", "{{.URL.ui}} ({{.Cred.email}} / {{.Cred.password}})"},
			},
			Env: []EnvVar{{"NOCODB_URL", "{{.URL.ui}}"}},
			Databases: []Database{
				{Name: "sqlite", Label: "use the internal SQLite database"},
				{
					Name: "postgres", Label: "use the PostgreSQL database", Service: "postgres",
					Env: []EnvVar{
						{"NC_DB", "pg://{{.DB.host}}:{{.DB.port}}?u={{query .DB.user}}&p={{query .DB.password}}&d=nocodb"},
					},
					Setup: []Container{createDatabase("nocodb")},
				},
			},
		},
		{
			Name:        "superset",
			Icon:        "apache-superset.png",
			Description: "Apache Superset business intelligence and data exploration web app",
			Version:     "6.1.0",
			Credentials: []Credential{{"user", "admin"}, {"password", "admin"}},
			Containers: []Container{{
				Name: "superset", Image: supersetImage, Build: supersetBuild,
				Routes:      []Route{{Key: "web", Sub: "superset", Port: 8088}},
				HealthCheck: []string{"CMD", "curl", "-fsS", "http://localhost:8088/health"},
				Env:         supersetCommon,
				Entrypoint:  supersetShell("exec /usr/bin/run-server.sh\n"),
				// Holds the SQLite metadata database.
				Volume: "/app/superset_home", VolumeName: "superset-data",
			}},
			Connection: []Detail{
				{"Web UI", "{{.URL.web}} ({{.Cred.user}} / {{.Cred.password}})"},
			},
			Env: []EnvVar{
				{"SUPERSET_URL", "{{.URL.web}}"},
				{"SUPERSET_ADMIN", "{{.Cred.user}}"},
				{"SUPERSET_ADMIN_PASSWORD", "{{.Cred.password}}"},
			},
			Databases: []Database{
				{
					Name: "sqlite", Label: "use the internal SQLite database",
					Env: supersetSQLite, Setup: []Container{supersetInit(supersetSQLite)},
					Connection: []Detail{{"Metadata store", "sqlite"}},
				},
				{
					Name: "postgres", Label: "use the PostgreSQL database", Service: "postgres",
					Env:        supersetPostgres,
					Setup:      []Container{createDatabase("superset"), supersetInit(supersetPostgres, "superset-db")},
					Connection: []Detail{{"Metadata store", "postgres"}},
				},
			},
		},
		{
			Name:        "lgtm",
			Icon:        "grafana.png",
			Description: "Grafana LGTM: Grafana, Loki, Tempo, Prometheus and an OpenTelemetry collector",
			Version:     "0.41.0",
			Credentials: []Credential{{"user", "admin"}, {"password", "admin"}},
			Containers: []Container{{
				Name: "lgtm", Image: "grafana/otel-lgtm",
				Ports:  []Port{{"otlp_grpc", 4317, 4317}, {"otlp_http", 4318, 4318}},
				Routes: []Route{{Key: "web", Sub: "grafana", Port: 3000}},
				// The image's own check covers Grafana, Loki, Tempo, Prometheus and the collector;
				// it skips components that are not listening, so also require both OTLP ports.
				HealthCheck: []string{"CMD", "bash", "-c",
					"/otel-lgtm/docker/healthcheck.sh >/dev/null && exec 3<>/dev/tcp/127.0.0.1/4317 && exec 4<>/dev/tcp/127.0.0.1/4318"},
				Env: []EnvVar{
					// Grafana builds its redirects and links from the root URL, so it must be the proxy URL.
					{"GF_SERVER_ROOT_URL", "{{.URL.web}}"},
					{"GF_SECURITY_ADMIN_USER", "{{.Cred.user}}"},
					{"GF_SECURITY_ADMIN_PASSWORD", "{{.Cred.password}}"},
					// The image turns anonymous admin access on unless told otherwise.
					{"GF_AUTH_ANONYMOUS_ENABLED", "false"},
				},
				// Telemetry, dashboards and Grafana users.
				Volume: "/data", VolumeName: "lgtm-data",
			}},
			Connection: []Detail{
				{"Grafana", "{{.URL.web}} ({{.Cred.user}} / {{.Cred.password}})"},
				{"OTLP gRPC", "{{.Host}}:{{.Port.otlp_grpc}}"},
				{"OTLP HTTP", "http://{{.Host}}:{{.Port.otlp_http}}"},
			},
			Env: []EnvVar{
				{"GRAFANA_URL", "{{.URL.web}}"},
				{"GRAFANA_ADMIN", "{{.Cred.user}}"},
				{"GRAFANA_ADMIN_PASSWORD", "{{.Cred.password}}"},
				{"OTEL_EXPORTER_OTLP_ENDPOINT", "http://{{.Host}}:{{.Port.otlp_http}}"},
				{"OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf"},
			},
		},
		{
			Name: "litellm",
			// Not in dashboard-icons or Simple Icons.
			Icon:        "mdi-router-network",
			Description: "LiteLLM AI gateway: one OpenAI-compatible API for Ollama and cloud models",
			Version:     "v1.113.4",
			Credentials: []Credential{{"master_key", "sk-devstack"}, {"user", "admin"}, {"password", "admin"}},
			Containers: []Container{{
				Name: "litellm", Image: "ghcr.io/berriai/litellm",
				Routes: []Route{{Key: "api", Sub: "litellm", Port: 4000}},
				// The image has no curl or wget, but python. The endpoint needs no key.
				HealthCheck: []string{"CMD", "python3", "-c",
					"import urllib.request; urllib.request.urlopen('http://127.0.0.1:4000/health/readiness', timeout=4)"},
				Env: []EnvVar{
					{"LITELLM_MASTER_KEY", "{{.Cred.master_key}}"},
					// Without this the proxy fetches its model price list from GitHub on every start.
					{"LITELLM_LOCAL_MODEL_COST_MAP", "True"},
				},
				// The proxy config is generated per stack when the container is
				// created; the image's own entrypoint then starts the proxy with it.
				Entrypoint: []string{"/bin/sh", "-c", `printf '%s' "$` + LiteLLMConfigEnv + `" > ` + liteLLMConfigPath +
					` && exec /app/docker-entrypoint.sh --config ` + liteLLMConfigPath + ` --port 4000`},
			}},
			Connection: []Detail{
				{"API", "{{.URL.api}}"},
				{"OpenAI base URL", "{{.URL.api}}/v1"},
				{"Master key", "{{.Cred.master_key}}"},
				{"Models", `{{if .Routed}}{{join .Routed ", "}}{{else}}none{{end}}`},
			},
			Env: []EnvVar{
				{"LITELLM_URL", "{{.URL.api}}"},
				{"OPENAI_BASE_URL", "{{.URL.api}}/v1"},
				{"OPENAI_API_KEY", "{{.Cred.master_key}}"},
			},
			Cache: &CacheMode{
				Label:      "cache responses in Redis",
				Service:    "redis",
				Connection: []Detail{{"Cache", "responses are cached in Redis"}},
			},
			Traces: &TraceMode{Service: "lgtm", Connection: []Detail{{"Traces", "sent to lgtm"}}},
			Databases: []Database{
				// No database: no admin UI and nothing kept across down.
				{Name: "none", Label: "no database"},
				{
					Name: "postgres", Label: "use the PostgreSQL database", Service: "postgres",
					Env: []EnvVar{
						{"DATABASE_URL", "postgresql://{{userinfo .DB.user .DB.password}}@{{.DB.host}}:{{.DB.port}}/litellm"},
						// Models added through the API or the admin UI are kept in the database.
						{"STORE_MODEL_IN_DB", "True"},
						// The admin UI needs the database to log in.
						{"UI_USERNAME", "{{.Cred.user}}"},
						{"UI_PASSWORD", "{{.Cred.password}}"},
					},
					Setup:      []Container{createDatabase("litellm")},
					Connection: []Detail{{"Admin UI", "{{.URL.api}}/ui ({{.Cred.user}} / {{.Cred.password}})"}},
				},
			},
		},
		{
			Name:        "n8n",
			Icon:        "n8n.png",
			Group:       "AI Agents",
			Description: "n8n workflow automation: webhooks, schedules and AI agents with a visual editor",
			Version:     "3.7.6",
			Credentials: []Credential{{"email", "admin@example.com"}, {"password", "Devstack-admin1"}},
			Containers: []Container{{
				Name: "n8n", Image: "docker.n8n.io/n8nio/n8n",
				Routes:      []Route{{Key: "ui", Sub: "n8n", Port: 5678}},
				HealthCheck: []string{"CMD", "wget", "-q", "-O", "/dev/null", "http://127.0.0.1:5678/healthz/readiness"},
				Env: append(slices.Clone(n8nCommon),
					// The owner is applied from these on every start; only the
					// password's bcrypt hash is given, never the password.
					EnvVar{"N8N_INSTANCE_OWNER_MANAGED_BY_ENV", "true"},
					EnvVar{"N8N_INSTANCE_OWNER_EMAIL", "{{.Cred.email}}"},
					EnvVar{"N8N_INSTANCE_OWNER_PASSWORD_HASH", "{{bcrypt .Cred.password}}"},
					// Links, OAuth callbacks and webhook URLs name the proxy URL.
					EnvVar{"N8N_EDITOR_BASE_URL", "{{.URL.ui}}"},
					EnvVar{"WEBHOOK_URL", "{{.URL.ui}}/"},
					EnvVar{"N8N_PROXY_HOPS", "1"},
					// Imported workflows keep the ids of their files.
					EnvVar{"N8N_WORKFLOWS_ALLOW_CUSTOM_IDS", "true"},
					// The editor is served over plain http.
					EnvVar{"N8N_SECURE_COOKIE", "false"}),
				// Holds the SQLite database and n8n's settings.
				Volume: "/home/node/.n8n",
			}},
			Connection: []Detail{
				{"Editor", "{{.URL.ui}} ({{.Cred.email}} / {{.Cred.password}})"},
				{"Webhook base URL", "{{.URL.ui}}/webhook"},
			},
			Env: []EnvVar{
				{"N8N_URL", "{{.URL.ui}}"},
				{"N8N_WEBHOOK_URL", "{{.URL.ui}}/webhook"},
				{"N8N_OWNER_EMAIL", "{{.Cred.email}}"},
				{"N8N_OWNER_PASSWORD", "{{.Cred.password}}"},
			},
			Mail: &MailMode{
				Service: "mailpit",
				// Mailpit's SMTP port on the stack network, which takes any mail.
				Env: []EnvVar{
					{"N8N_EMAIL_MODE", "smtp"},
					{"N8N_SMTP_HOST", "mailpit"},
					{"N8N_SMTP_PORT", "1025"},
					{"N8N_SMTP_SSL", "false"},
					{"N8N_SMTP_SENDER", "n8n@devstack.localhost"},
				},
				Connection: []Detail{{"Email", "sent to Mailpit"}},
			},
			Queue: &QueueMode{
				Label: "queue mode with Redis workers", Database: "postgres",
				Service: "redis", MaxWorkers: 8,
				Env: []EnvVar{
					{"EXECUTIONS_MODE", "queue"},
					{"QUEUE_BULL_REDIS_HOST", "redis"},
					{"QUEUE_BULL_REDIS_PORT", "6379"},
				},
				// Runs started from the editor go to the workers too.
				MainEnv: []EnvVar{{"OFFLOAD_MANUAL_EXECUTIONS_TO_WORKERS", "true"}},
				Worker: Container{
					Name: "n8n-worker", Image: "docker.n8n.io/n8nio/n8n", Role: "worker",
					// The worker's health endpoint is off unless asked for.
					HealthCheck: []string{"CMD", "wget", "-q", "-O", "/dev/null", "http://127.0.0.1:5678/healthz"},
					Env:         append(slices.Clone(n8nCommon), EnvVar{"QUEUE_HEALTH_CHECK_ACTIVE", "true"}),
					Entrypoint:  []string{"tini", "--", "/docker-entrypoint.sh", "worker"},
					// The main container runs the database migrations first.
					DependsOn: []string{"n8n"},
				},
			},
			Databases: []Database{
				{Name: "sqlite", Label: "use the internal SQLite database"},
				{
					Name: "postgres", Label: "use the PostgreSQL database", Service: "postgres",
					Env: []EnvVar{
						{"DB_TYPE", "postgresdb"},
						{"DB_POSTGRESDB_HOST", "{{.DB.host}}"},
						{"DB_POSTGRESDB_PORT", "{{.DB.port}}"},
						{"DB_POSTGRESDB_DATABASE", "n8n"},
						{"DB_POSTGRESDB_USER", "{{.DB.user}}"},
						{"DB_POSTGRESDB_PASSWORD", "{{.DB.password}}"},
					},
					Setup: []Container{createDatabase("n8n")},
				},
			},
		},
		{
			Name:        "activepieces",
			Icon:        "activepieces.png",
			Group:       "AI Agents",
			Description: "Activepieces workflow automation: no-code flows with webhooks, schedules and AI agents",
			Version:     "0.95.0",
			Credentials: []Credential{{"email", "admin@example.com"}, {"password", "Devstack-admin1"}},
			Containers: []Container{{
				Name: "activepieces", Image: "activepieces/activepieces",
				Routes:      []Route{{Key: "ui", Sub: "activepieces", Port: 80}},
				HealthCheck: []string{"CMD", "curl", "-fsS", "http://127.0.0.1:80/api/v1/health"},
				Env: append(slices.Clone(activepiecesCommon),
					// Links, OAuth redirects and webhook URLs name the proxy URL.
					EnvVar{"AP_FRONTEND_URL", "{{.URL.ui}}"},
					// Without a queue service the queue lives in memory.
					EnvVar{"AP_REDIS_TYPE", "MEMORY"}),
				// Holds the PGlite database and Activepieces' own files.
				Volume: "/root/.activepieces",
			}},
			Connection: []Detail{
				{"UI", "{{.URL.ui}} ({{.Cred.email}} / {{.Cred.password}})"},
				{"Webhook base URL", "{{.URL.ui}}/api/v1/webhooks"},
			},
			Env: []EnvVar{
				{"ACTIVEPIECES_URL", "{{.URL.ui}}"},
				{"ACTIVEPIECES_WEBHOOK_URL", "{{.URL.ui}}/api/v1/webhooks"},
				{"ACTIVEPIECES_ADMIN_EMAIL", "{{.Cred.email}}"},
				{"ACTIVEPIECES_ADMIN_PASSWORD", "{{.Cred.password}}"},
			},
			Mail: &MailMode{
				Service: "mailpit",
				// Activepieces sends only when it has a login for the server as well as
				// its host and port; Mailpit's SMTP port on the stack network takes any.
				Env: []EnvVar{
					{"AP_SMTP_HOST", "mailpit"},
					{"AP_SMTP_PORT", "1025"},
					{"AP_SMTP_USERNAME", "devstack"},
					{"AP_SMTP_PASSWORD", "devstack"},
					{"AP_SMTP_SENDER_EMAIL", "activepieces@devstack.localhost"},
					{"AP_SMTP_SENDER_NAME", "Activepieces"},
				},
				Connection: []Detail{{"Email", "sent to Mailpit"}},
			},
			Queue: &QueueMode{
				Label: "queue mode with Redis workers", Database: "postgres",
				Service: "redis", MaxWorkers: 8,
				Env: []EnvVar{
					{"AP_REDIS_TYPE", "STANDALONE"},
					{"AP_REDIS_HOST", "redis"},
					{"AP_REDIS_PORT", "6379"},
					// n8n's queue is in database 0 of the same Redis.
					{"AP_REDIS_DB", "1"},
				},
				// The main container only serves; the workers run the flows.
				MainEnv: []EnvVar{{"AP_CONTAINER_TYPE", "APP"}},
				Worker: Container{
					Name: "activepieces-worker", Image: "activepieces/activepieces", Role: "worker",
					// A worker has no UI: it serves only its health check, once it polls for jobs.
					HealthCheck: []string{"CMD", "curl", "-fsS", "http://127.0.0.1:80/worker/health"},
					Env: append(slices.Clone(activepiecesCommon),
						EnvVar{"AP_CONTAINER_TYPE", "WORKER"},
						// A worker reaches the main container on the stack network.
						EnvVar{"AP_FRONTEND_URL", "http://activepieces"}),
					// The main container runs the database migrations first.
					DependsOn: []string{"activepieces"},
				},
			},
			Databases: []Database{
				{
					Name: "pglite", Label: "use the embedded PGlite database",
					Env: []EnvVar{{"AP_DB_TYPE", "PGLITE"}},
				},
				{
					Name: "postgres", Label: "use the PostgreSQL database", Service: "postgres",
					Env: []EnvVar{
						{"AP_DB_TYPE", "POSTGRES"},
						{"AP_POSTGRES_HOST", "{{.DB.host}}"},
						{"AP_POSTGRES_PORT", "{{.DB.port}}"},
						{"AP_POSTGRES_DATABASE", "activepieces"},
						{"AP_POSTGRES_USERNAME", "{{.DB.user}}"},
						{"AP_POSTGRES_PASSWORD", "{{.DB.password}}"},
					},
					Setup: []Container{createDatabase("activepieces")},
				},
			},
		},
	}
}
