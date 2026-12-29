package config

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/catalog"
)

const apQueueYAML = "services:\n  activepieces:\n    database: postgres\n    queue: true\n"

func TestResolveAddsPostgresForActivepiecesKeepingItsDataThereAndNotWhenNamedOnTheCommandLine(t *testing.T) { // AC13
	f := mustLoad(t, "services:\n  activepieces:\n    database: postgres\n")
	got, err := Resolve(nil, f)
	if err != nil || !reflect.DeepEqual(names(got), []string{"postgres", "activepieces"}) || got[1].Database != "postgres" {
		t.Fatalf("Resolve = %v, %v", names(got), err)
	}
	if cs := got[1].Containers(); len(cs) != 2 || cs[1].Name != "activepieces-db" || !slices.Contains(cs[0].DependsOn, "activepieces-db") {
		t.Errorf("containers = %+v", cs)
	}
	got, err = Resolve([]string{"activepieces"}, f)
	if err != nil || !reflect.DeepEqual(names(got), []string{"activepieces"}) || got[0].Database != "" {
		t.Errorf("named on the command line: %v, %v", got, err)
	}
	if got[0].DatabaseService().Name != "pglite" {
		t.Errorf("database = %+v", got[0].DatabaseService())
	}
}

func TestResolveRejectsAnActivepiecesDatabaseThatIsNotPGliteOrPostgres(t *testing.T) { // AC14
	_, err := Resolve(nil, mustLoad(t, "services:\n  activepieces:\n    database: mysql\n"))
	if err == nil || !strings.Contains(err.Error(), `activepieces: unknown database "mysql" (valid: pglite, postgres)`) {
		t.Errorf("err = %v", err)
	}
}

func TestResolveStartsActivepiecesInQueueModeWithOneWorkerByDefaultAndTheConfiguredNumber(t *testing.T) { // AC15, AC16
	got, err := Resolve(nil, mustLoad(t, apQueueYAML))
	if err != nil {
		t.Fatal(err)
	}
	ap := got[len(got)-1]
	if ap.Service.Name != "activepieces" || !ap.Queue || ap.Workers != 1 {
		t.Fatalf("activepieces = queue %v workers %d", ap.Queue, ap.Workers)
	}
	got, err = Resolve(nil, mustLoad(t, apQueueYAML+"    workers: 3\n"))
	if err != nil || got[len(got)-1].Workers != 3 {
		t.Fatalf("workers: %v %v", got, err)
	}
}

func TestActivepiecesInQueueModeRunsAWorkerPerWorkerAfterTheMainContainerWithoutRoutes(t *testing.T) { // AC15
	got, _ := Resolve(nil, mustLoad(t, apQueueYAML+"    workers: 2\n"))
	cs := got[len(got)-1].Containers()
	var cn []string
	for _, c := range cs {
		cn = append(cn, c.Name)
	}
	if !reflect.DeepEqual(cn, []string{"activepieces", "activepieces-worker-1", "activepieces-worker-2", "activepieces-db"}) {
		t.Fatalf("containers = %v", cn)
	}
	env := func(c catalog.Container) map[string]string {
		m := map[string]string{}
		for _, e := range c.Env {
			m[e.Key] = e.Template
		}
		return m
	}
	main, w := env(cs[0]), env(cs[1])
	for _, k := range []string{"AP_REDIS_HOST", "AP_DB_TYPE", "AP_POSTGRES_HOST", "AP_ENCRYPTION_KEY", "AP_JWT_SECRET"} {
		if main[k] == "" || w[k] != main[k] {
			t.Errorf("%s: main %q, worker %q", k, main[k], w[k])
		}
	}
	// Queue mode replaces the in-memory queue, and splits the container types.
	if main["AP_REDIS_TYPE"] != "STANDALONE" || w["AP_REDIS_TYPE"] != "STANDALONE" || main["AP_CONTAINER_TYPE"] != "APP" || w["AP_CONTAINER_TYPE"] != "WORKER" {
		t.Errorf("redis type / container type: main %v, worker %v", main, w)
	}
	if !slices.Equal(cs[1].DependsOn, []string{"activepieces"}) || len(cs[1].Routes) != 0 {
		t.Errorf("worker = %+v", cs[1])
	}
}

func TestActivepiecesInQueueModeShowsTheModeAndWorkerCount(t *testing.T) { // AC33
	got, _ := Resolve(nil, mustLoad(t, apQueueYAML+"    workers: 2\n"))
	var found bool
	for _, d := range got[len(got)-1].Connection() {
		found = found || d.Template == "queue mode, 2 worker(s)"
	}
	if !found {
		t.Errorf("connection = %+v", got[len(got)-1].Connection())
	}
	single, _ := Resolve(nil, mustLoad(t, "services:\n  activepieces:\n"))
	for _, d := range single[0].Connection() {
		if strings.Contains(d.Template, "queue") {
			t.Errorf("single activepieces shows %+v", d)
		}
	}
}

func TestResolveRejectsInvalidActivepiecesQueueSettings(t *testing.T) { // AC16, AC17
	tests := map[string]string{
		"services:\n  activepieces:\n    queue: true\n":                       "activepieces: queue mode needs database: postgres",
		"services:\n  activepieces:\n    database: pglite\n    queue: true\n": "activepieces: queue mode needs database: postgres",
		"services:\n  activepieces:\n    queue: maybe\n":                      "activepieces: queue must be true or false",
		"services:\n  activepieces:\n    workers: 2\n":                        "activepieces: workers needs queue: true",
		apQueueYAML + "    workers: 0\n":                                      "activepieces: workers must be a whole number from 1 to 8",
		apQueueYAML + "    workers: 9\n":                                      "activepieces: workers must be a whole number from 1 to 8",
		apQueueYAML + "    workers: 2.5\n":                                    "activepieces: workers must be a whole number from 1 to 8",
	}
	for body, want := range tests {
		_, err := Resolve(nil, mustLoad(t, body))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", body, err, want)
		}
	}
	for _, ok := range []string{apQueueYAML + "    workers: 1\n", apQueueYAML + "    workers: 8\n"} {
		if _, err := Resolve(nil, mustLoad(t, ok)); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
}

func TestResolveDoesNotStartActivepiecesInQueueModeWhenNamedOnTheCommandLine(t *testing.T) { // AC13
	got, err := Resolve([]string{"activepieces"}, mustLoad(t, apQueueYAML))
	if err != nil || got[0].Queue || got[0].Workers != 0 || len(got[0].Containers()) != 1 {
		t.Errorf("Resolve = %+v, %v", got, err)
	}
}

func TestN8NAndActivepiecesCanBothRunInQueueModeSharingRedis(t *testing.T) { // AC37
	got, err := Resolve(nil, mustLoad(t, "services:\n  n8n:\n    database: postgres\n    queue: true\n  activepieces:\n    database: postgres\n    queue: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, r := range got {
		for _, c := range r.Containers() {
			if seen[c.Name] {
				t.Errorf("container %q is run twice", c.Name)
			}
			seen[c.Name] = true
		}
	}
	for _, want := range []string{"n8n", "n8n-worker-1", "n8n-db", "activepieces", "activepieces-worker-1", "activepieces-db", "postgres"} {
		if !seen[want] {
			t.Errorf("no container %q in %v", want, seen)
		}
	}
}
