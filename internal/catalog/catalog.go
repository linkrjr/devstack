// Package catalog is the built-in list of services devstack can run.
// It is plain data: later commands read it, nothing here talks to Docker.
package catalog

import (
	"net/url"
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
}

// Container is one image the service runs. Its tag is Service.Version + TagSuffix.
type Container struct {
	Name      string
	Image     string
	TagSuffix string
	Ports     []Port
	// HealthCheck is a compose-style test, e.g. {"CMD", "redis-cli", "ping"}.
	HealthCheck []string
}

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

// EnvVar is one KEY=VALUE line printed by env. Template uses the same
// placeholders as Detail.
type EnvVar struct {
	Key      string
	Template string
}

// Ref is the image reference for the given service version.
func (c Container) Ref(version string) string {
	return c.Image + ":" + version + c.TagSuffix
}

// Values feeds Detail and EnvVar templates: {{.Host}}, {{.Port.<name>}}
// and {{.Cred.<name>}}.
type Values struct {
	Host string
	Port map[string]int
	Cred map[string]string
}

// Defaults returns the service's default ports and credentials.
func (s Service) Defaults() Values {
	v := Values{Host: "localhost", Port: map[string]int{}, Cred: map[string]string{}}
	for _, p := range s.Ports() {
		v.Port[p.Name] = p.Host
	}
	for _, c := range s.Credentials {
		v.Cred[c.Name] = c.Value
	}
	return v
}

// funcs are available to templates; userinfo percent-escapes credentials
// so they stay valid inside a URL.
var funcs = template.FuncMap{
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

// Ports returns every port of every container, in container order.
func (s Service) Ports() []Port {
	var out []Port
	for _, c := range s.Containers {
		out = append(out, c.Ports...)
	}
	return out
}

// All returns the built-in services in display order. Health checks are
// the literal commands run inside the container, so the compose writer
// must escape any "$".
func All() []Service {
	return []Service{
		{
			Name:        "floci-aws",
			Description: "Local AWS API emulator behind a single endpoint",
			Version:     "2.4.0",
			Credentials: []Credential{{"access_key_id", "test"}, {"secret_access_key", "test"}, {"region", "us-east-1"}},
			Containers: []Container{{
				Name: "floci-aws", Image: "floci/floci",
				Ports:       []Port{{"api", 4566, 4566}},
				HealthCheck: []string{"CMD-SHELL", "wget -qO- http://localhost:4566/_localstack/health"},
			}},
			Connection: []Detail{
				{"Endpoint", "http://{{.Host}}:{{.Port.api}}"},
				{"Credentials", "{{.Cred.access_key_id}} / {{.Cred.secret_access_key}} (region {{.Cred.region}})"},
			},
			Env: []EnvVar{
				{"AWS_ENDPOINT_URL", "http://{{.Host}}:{{.Port.api}}"},
				{"AWS_ACCESS_KEY_ID", "{{.Cred.access_key_id}}"},
				{"AWS_SECRET_ACCESS_KEY", "{{.Cred.secret_access_key}}"},
				{"AWS_DEFAULT_REGION", "{{.Cred.region}}"},
			},
		},
		{
			Name:        "postgres",
			Description: "PostgreSQL relational database",
			Version:     "18",
			Credentials: []Credential{{"user", "postgres"}, {"password", "postgres"}, {"database", "postgres"}},
			Containers: []Container{{
				Name: "postgres", Image: "postgres",
				Ports:       []Port{{"postgres", 5432, 5432}},
				HealthCheck: []string{"CMD-SHELL", `pg_isready -U "$POSTGRES_USER" -d "$POSTGRES_DB"`},
			}},
			Connection: []Detail{
				{"URL", "postgres://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.postgres}}/{{.Cred.database}}"},
			},
			Env: []EnvVar{
				{"DATABASE_URL", "postgres://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.postgres}}/{{.Cred.database}}"},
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
				Ports:       []Port{{"amqp", 5672, 5672}, {"ui", 15672, 15672}},
				HealthCheck: []string{"CMD", "rabbitmq-diagnostics", "-q", "ping"},
			}},
			Connection: []Detail{
				{"AMQP", "amqp://{{userinfo .Cred.user .Cred.password}}@{{.Host}}:{{.Port.amqp}}/"},
				{"Web UI", "http://{{.Host}}:{{.Port.ui}} ({{.Cred.user}} / {{.Cred.password}})"},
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
				Ports:       []Port{{"smtp", 1025, 1025}, {"ui", 8025, 8025}},
				HealthCheck: []string{"CMD", "/mailpit", "readyz"},
			}},
			Connection: []Detail{
				{"SMTP", "{{.Host}}:{{.Port.smtp}}"},
				{"Web UI", "http://{{.Host}}:{{.Port.ui}}"},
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
					Ports:       []Port{{"elasticsearch", 9200, 9200}},
					HealthCheck: []string{"CMD-SHELL", `curl -fs -u "elastic:$ELASTIC_PASSWORD" http://localhost:9200/_cluster/health`},
				},
				{
					Name: "logstash", Image: "docker.elastic.co/logstash/logstash",
					Ports:       []Port{{"logstash", 5044, 5044}},
					HealthCheck: []string{"CMD-SHELL", "curl -fs http://localhost:9600"},
				},
				{
					Name: "kibana", Image: "docker.elastic.co/kibana/kibana",
					Ports:       []Port{{"kibana", 5601, 5601}},
					HealthCheck: []string{"CMD-SHELL", "curl -fs http://localhost:5601/api/status"},
				},
			},
			Connection: []Detail{
				{"Elasticsearch", "http://{{.Host}}:{{.Port.elasticsearch}} ({{.Cred.user}} / {{.Cred.password}})"},
				{"Logstash (beats)", "{{.Host}}:{{.Port.logstash}}"},
				{"Kibana", "http://{{.Host}}:{{.Port.kibana}} ({{.Cred.user}} / {{.Cred.password}})"},
			},
			Env: []EnvVar{
				{"ELASTICSEARCH_URL", "http://{{.Host}}:{{.Port.elasticsearch}}"},
				{"ELASTICSEARCH_USERNAME", "{{.Cred.user}}"},
				{"ELASTICSEARCH_PASSWORD", "{{.Cred.password}}"},
				{"LOGSTASH_HOST", "{{.Host}}:{{.Port.logstash}}"},
				{"KIBANA_URL", "http://{{.Host}}:{{.Port.kibana}}"},
			},
		},
		{
			Name:        "vault",
			Description: "HashiCorp Vault in dev mode with a known root token",
			Version:     "1.21",
			Credentials: []Credential{{"token", "root"}},
			Containers: []Container{{
				Name: "vault", Image: "hashicorp/vault",
				Ports:       []Port{{"api", 8200, 8200}},
				HealthCheck: []string{"CMD-SHELL", "VAULT_ADDR=http://127.0.0.1:8200 vault status"},
			}},
			Connection: []Detail{
				{"Address", "http://{{.Host}}:{{.Port.api}}"},
				{"Root token", "{{.Cred.token}}"},
				{"Web UI", "http://{{.Host}}:{{.Port.api}}/ui"},
			},
			Env: []EnvVar{
				{"VAULT_ADDR", "http://{{.Host}}:{{.Port.api}}"},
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
			}},
			Connection: []Detail{{"Bootstrap server", "{{.Host}}:{{.Port.broker}}"}},
			Env:        []EnvVar{{"KAFKA_BROKERS", "{{.Host}}:{{.Port.broker}}"}},
		},
		{
			Name:        "forgejo",
			Description: "Self-hosted git forge with web UI, git over HTTP and SSH",
			Version:     "17",
			Credentials: []Credential{{"user", "devstack"}, {"password", "devstack-admin"}},
			Containers: []Container{{
				Name: "forgejo", Image: "codeberg.org/forgejo/forgejo",
				Ports:       []Port{{"http", 3000, 3000}, {"ssh", 22, 2222}},
				HealthCheck: []string{"CMD-SHELL", "curl -fs http://localhost:3000/api/healthz"},
			}},
			Connection: []Detail{
				{"Web UI", "http://{{.Host}}:{{.Port.http}} ({{.Cred.user}} / {{.Cred.password}})"},
				{"Git over SSH", "ssh://git@{{.Host}}:{{.Port.ssh}}"},
			},
			Env: []EnvVar{
				{"FORGEJO_URL", "http://{{.Host}}:{{.Port.http}}"},
				{"FORGEJO_SSH_URL", "ssh://git@{{.Host}}:{{.Port.ssh}}"},
			},
		},
	}
}
