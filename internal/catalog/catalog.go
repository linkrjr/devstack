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
)

// Service is one selectable catalog entry. It may run several containers
// (elk), all sharing one Version.
type Service struct {
	Name        string
	Description string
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
	Ports     []Port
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
	return c.Image + ":" + version + c.TagSuffix
}

// Values feeds Detail and EnvVar templates: {{.Host}}, {{.Port.<name>}},
// {{.Cred.<name>}}, {{.Models}}, {{.Project}} and, once Expose has run,
// {{.URL.<route>}} and {{.Addr.<route>}}.
type Values struct {
	Host   string
	Port   map[string]int
	Cred   map[string]string
	Models []string
	// Project names the project in proxy hostnames.
	Project string
	// URL and Addr are each route's base URL and host:port through the proxy.
	URL  map[string]string
	Addr map[string]string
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
// join joins a string list.
var funcs = template.FuncMap{
	"join":     strings.Join,
	"json":     func(s string) (string, error) { b, err := json.Marshal(s); return string(b), err },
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

// All returns the built-in services in display order. Health checks are
// the literal commands run inside the container, so the compose writer
// must escape any "$".
func All() []Service {
	return []Service{
		Floci("aws", nil, false),
		{
			Name:        "postgres",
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
	}
}
