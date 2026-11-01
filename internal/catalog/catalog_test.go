package catalog

import (
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestAllReturnsEveryV1ServiceInOrder(t *testing.T) {
	var got []string
	for _, s := range All() {
		got = append(got, s.Name)
	}
	want := []string{"floci-aws", "postgres", "redis", "rabbitmq", "mailpit", "elk", "vault", "kafka", "forgejo"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("service names = %v, want %v", got, want)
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
			if len(s.Ports()) == 0 {
				t.Error("no host ports")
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

func TestEveryTemplateRendersWithDefaultValues(t *testing.T) {
	for _, s := range All() {
		v := s.Defaults()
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

func TestContainerRefAppendsTagSuffixToVersion(t *testing.T) {
	c := byName(t, "rabbitmq").Containers[0]
	if got, want := c.Ref("4"), "rabbitmq:4-management"; got != want {
		t.Errorf("Ref = %q, want %q", got, want)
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
