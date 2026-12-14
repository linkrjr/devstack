package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestResolveLiteLLMDatabasePostgresAddsThePostgresService(t *testing.T) {
	got, err := Resolve(nil, mustLoad(t, "services:\n  litellm:\n    database: postgres\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names(got), []string{"postgres", "litellm"}) || got[1].Database != "postgres" {
		t.Errorf("services = %v, litellm database = %q", names(got), got[1].Database)
	}
}

func TestResolveLiteLLMWithoutADatabaseRunsAloneWithNoDatabase(t *testing.T) {
	for _, body := range []string{"services:\n  litellm:\n", "services:\n  litellm:\n    database: none\n"} {
		got, err := Resolve(nil, mustLoad(t, body))
		if err != nil || !reflect.DeepEqual(names(got), []string{"litellm"}) {
			t.Fatalf("%q: %v, %v", body, names(got), err)
		}
		if db := got[0].DatabaseService(); db.Service != "" || len(db.Env) != 0 || len(db.Connection) != 0 {
			t.Errorf("%q: database = %+v, want none", body, db)
		}
	}
}

func TestResolveRejectsAnUnknownLiteLLMDatabase(t *testing.T) {
	_, err := Resolve(nil, mustLoad(t, "services:\n  litellm:\n    database: sqlite\n"))
	if err == nil || !strings.Contains(err.Error(), `litellm: unknown database "sqlite" (valid: none, postgres)`) {
		t.Errorf("err = %v", err)
	}
}

func TestLiteLLMConnectionShowsTheAdminUIOnlyInPostgresMode(t *testing.T) {
	for db, want := range map[string]bool{"none": false, "postgres": true} {
		got, _ := Resolve([]string{"litellm"}, nil)
		got[0].Database = db
		var shown bool
		for _, d := range got[0].Connection() {
			shown = shown || d.Label == "Admin UI"
		}
		if shown != want {
			t.Errorf("database %q: admin UI shown = %v, want %v", db, shown, want)
		}
	}
}

func TestMarshalWritesLiteLLMsDatabaseOnlyForPostgres(t *testing.T) {
	rs, _ := Resolve([]string{"litellm"}, nil)
	for db, want := range map[string]string{"": "services:\n  litellm:\n", "none": "services:\n  litellm:\n", "postgres": "services:\n  litellm:\n    database: postgres\n"} {
		rs[0].Database = db
		if b, err := Marshal(rs); err != nil || string(b) != want {
			t.Errorf("database %q: Marshal = %q, %v; want %q", db, b, err, want)
		}
	}
}

func TestMarshalOutputWithLiteLLMOnPostgresResolvesToTheSameDatabase(t *testing.T) {
	rs, _ := Resolve([]string{"litellm"}, nil)
	rs[0].Database = "postgres"
	b, _ := Marshal(rs)
	again, err := Resolve(nil, mustLoad(t, string(b)))
	if err != nil || len(again) != 2 || again[1].Database != "postgres" {
		t.Errorf("Resolve = %v, %v", names(again), err)
	}
}
