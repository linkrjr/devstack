package stack

import (
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
)

func TestDefinitionRunsLiteLLMOnItsOwnDatabaseOfTheStacksPostgresAndWaitsForItToBeCreated(t *testing.T) {
	pg := spec(t, "postgres")
	pg.Values.Cred["password"] = "a&b@c"
	f := definition(t, "p", pg, withDatabase(t, "litellm", "postgres"))
	ll := f.Services["litellm"]
	want := map[string]string{
		"DATABASE_URL":      "postgresql://postgres:a&b%40c@postgres:5432/litellm",
		"STORE_MODEL_IN_DB": "True",
		"UI_USERNAME":       "admin",
		"UI_PASSWORD":       "admin",
	}
	for k, v := range want {
		if ll.Environment[k] != v {
			t.Errorf("%s = %q, want %q", k, ll.Environment[k], v)
		}
	}
	if ll.DependsOn["litellm-db"].Condition != "service_completed_successfully" {
		t.Errorf("litellm depends_on = %v, want litellm-db completed", ll.DependsOn)
	}
	db := f.Services["litellm-db"]
	if db.Image != "postgres:18" || db.Labels["devstack.service"] != "litellm" {
		t.Errorf("litellm-db = %+v", db)
	}
}

func TestDefinitionGivesLiteLLMPostgresModeTheConfiguredAdminLoginWithoutAVolume(t *testing.T) {
	sp := withDatabase(t, "litellm", "postgres")
	sp.Values.Cred["user"], sp.Values.Cred["password"] = "me", "pw"
	f := definition(t, "p", spec(t, "postgres"), sp)
	if env := f.Services["litellm"].Environment; env["UI_USERNAME"] != "me" || env["UI_PASSWORD"] != "pw" {
		t.Errorf("env = %v", env)
	}
	if len(f.Services["litellm"].Volumes) != 0 || len(f.Volumes) != 1 { // only postgres's
		t.Errorf("litellm volumes = %v, compose volumes = %v", f.Services["litellm"].Volumes, f.Volumes)
	}
}

func TestDefinitionKeepsLiteLLMWithoutDatabaseOrAdminUIByDefault(t *testing.T) {
	for _, db := range []string{"", "none"} {
		f := definition(t, "p", withDatabase(t, "litellm", db))
		ll := f.Services["litellm"]
		for _, k := range []string{"DATABASE_URL", "STORE_MODEL_IN_DB", "UI_USERNAME", "UI_PASSWORD"} {
			if _, ok := ll.Environment[k]; ok {
				t.Errorf("database %q: %s is set without a database", db, k)
			}
		}
		if len(ll.DependsOn) != 0 || len(f.Services) != 1 || len(f.Volumes) != 0 {
			t.Errorf("database %q: depends_on %v, services %d, volumes %v; want a lone container with no data", db, ll.DependsOn, len(f.Services), f.Volumes)
		}
	}
}

func TestDefinitionRecordsLiteLLMsDatabaseInTheSettingsLabel(t *testing.T) {
	f := definition(t, "p", spec(t, "postgres"), withDatabase(t, "litellm", "postgres"))
	if got := f.Services["litellm"].Labels[settingsLabel]; !strings.Contains(got, `"database":"postgres"`) {
		t.Errorf("settings label = %q", got)
	}
}

func TestDefinitionFailsWhenLiteLLMKeepsItsDataInAPostgresThatIsNotInTheStack(t *testing.T) {
	if _, err := Definition("p", []config.Resolved{withDatabase(t, "litellm", "postgres")}); err == nil || !strings.Contains(err.Error(), "postgres") {
		t.Errorf("err = %v, want one naming postgres", err)
	}
}

func TestUpSuggestsALongerTimeoutWhenLiteLLMIsNotHealthyInTime(t *testing.T) {
	starting := []Container{{Service: "litellm", State: "running", Health: "starting"}}
	f := &fakeDocker{snapshots: [][]Container{starting}}
	_, err := up(t, f, 20*time.Millisecond, spec(t, "litellm"))
	if err == nil {
		t.Fatal("up succeeded")
	}
	for _, want := range []string{"litellm", "devstack logs", "--timeout"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}

func TestUpDoesNotSuggestALongerTimeoutForOtherServices(t *testing.T) {
	starting := []Container{{Service: "redis", State: "running", Health: "starting"}}
	f := &fakeDocker{snapshots: [][]Container{starting}}
	_, err := up(t, f, 20*time.Millisecond, resolved(t, "redis", nil))
	if err == nil || strings.Contains(err.Error(), "--timeout") {
		t.Errorf("err = %v", err)
	}
}
