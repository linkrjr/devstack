package stack

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// workflowFolder writes the named files with their content to a new folder.
func workflowFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const (
	reportWithID = `{"id":"abc123","name":"Daily report","active":true,"nodes":[{"name":"Start"}],"connections":{},"settings":{"executionOrder":"v1"},"tags":[{"name":"x"}]}`
	reportNoID   = `{"name":"Weekly report","nodes":[],"connections":{}}`
)

func importedNames(f *fakeN8N) []string {
	var out []string
	for _, w := range f.imported {
		out = append(out, w["name"].(string))
	}
	return out
}

func TestImportWorkflowsAddsEachJSONFileN8NLacksInFileOrderAndPrintsALinePerWorkflow(t *testing.T) {
	f, api := newFakeN8N(t)
	dir := workflowFolder(t, map[string]string{"b.json": reportNoID, "a.json": reportWithID, "notes.txt": "x", "sub/c.json": reportWithID})
	var out strings.Builder
	if err := api.importWorkflows(context.Background(), dir, &out); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(importedNames(f), ","); got != "Daily report,Weekly report" {
		t.Errorf("imported %q", got)
	}
	if want := "n8n: imported workflow \"Daily report\"\nn8n: imported workflow \"Weekly report\"\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
}

func TestImportWorkflowsSendsTheWorkflowInactiveWithItsIDAndWithoutTags(t *testing.T) {
	f, api := newFakeN8N(t)
	if err := api.importWorkflows(context.Background(), workflowFolder(t, map[string]string{"a.json": reportWithID}), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	w := f.imported[0]
	if w["active"] != false || w["id"] != "abc123" || w["settings"] == nil || w["nodes"] == nil || w["connections"] == nil {
		t.Errorf("posted %v", w)
	}
	if _, ok := w["tags"]; ok {
		t.Errorf("posted tags: %v", w)
	}
	f, api = newFakeN8N(t)
	_ = api.importWorkflows(context.Background(), workflowFolder(t, map[string]string{"a.json": reportNoID}), &strings.Builder{})
	if _, ok := f.imported[0]["id"]; ok || f.imported[0]["active"] != false {
		t.Errorf("posted %v", f.imported[0])
	}
}

func TestImportWorkflowsCountsAWorkflowPresentByIDWhateverItsNameAndByNameWhenTheFileHasNoID(t *testing.T) {
	f, api := newFakeN8N(t)
	f.workflows = []map[string]string{{"id": "abc123", "name": "Renamed in n8n"}, {"id": "zzz", "name": "Weekly report"}}
	var out strings.Builder
	dir := workflowFolder(t, map[string]string{"a.json": reportWithID, "b.json": reportNoID,
		"c.json": `{"id":"other","name":"Weekly report","nodes":[],"connections":{}}`})
	if err := api.importWorkflows(context.Background(), dir, &out); err != nil {
		t.Fatal(err)
	}
	// a: id present; b: no id, name present; c: id "other" is not there, so it is imported despite its name.
	if got := strings.Join(importedNames(f), ","); got != "Weekly report" || len(f.imported) != 1 || f.imported[0]["id"] != "other" {
		t.Errorf("imported %v", f.imported)
	}
}

func TestImportWorkflowsFindsPresentWorkflowsAcrossPages(t *testing.T) {
	f, api := newFakeN8N(t)
	for i := 0; i < 250; i++ {
		f.workflows = append(f.workflows, map[string]string{"id": "w" + strconv.Itoa(i), "name": "n" + strconv.Itoa(i)})
	}
	f.workflows = append(f.workflows, map[string]string{"id": "abc123", "name": "Daily report"})
	var out strings.Builder
	if err := api.importWorkflows(context.Background(), workflowFolder(t, map[string]string{"a.json": reportWithID}), &out); err != nil || out.String() != "" || len(f.imported) != 0 {
		t.Errorf("err=%v output=%q imported=%v", err, out.String(), f.imported)
	}
}

func TestImportWorkflowsDoesNotLogInForAnEmptyOrMissingFolderOrOneWithoutJSON(t *testing.T) {
	f, api := newFakeN8N(t)
	for _, dir := range []string{workflowFolder(t, nil), workflowFolder(t, map[string]string{"readme.md": "x", "sub/a.json": reportWithID})} {
		var out strings.Builder
		if err := api.importWorkflows(context.Background(), dir, &out); err != nil || out.String() != "" {
			t.Errorf("err=%v output=%q", err, out.String())
		}
	}
	if len(f.requests) != 0 {
		t.Errorf("requests = %v", f.requests)
	}
}

func TestImportWorkflowsImportsTheOtherFilesThenFailsNamingEachBadFileAndTheReason(t *testing.T) {
	f, api := newFakeN8N(t)
	dir := workflowFolder(t, map[string]string{
		"a-bad.json":    `{not json`,
		"b-good.json":   reportNoID,
		"c-notwf.json":  `{"hello":"world"}`,
		"d-array.json":  `[]`,
		"e-noname.json": `{"nodes":[],"connections":{}}`,
	})
	var out strings.Builder
	err := api.importWorkflows(context.Background(), dir, &out)
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{"a-bad.json", "c-notwf.json", "d-array.json", "e-noname.json", "not valid JSON", "not an n8n workflow"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "b-good.json") {
		t.Errorf("error names the good file: %v", err)
	}
	if out.String() != "n8n: imported workflow \"Weekly report\"\n" || len(f.imported) != 1 {
		t.Errorf("output = %q, imported = %v", out.String(), f.imported)
	}
}

func TestImportWorkflowsKeepsGoingWhenN8NRefusesOneWorkflowAndNamesItsFile(t *testing.T) {
	f, api := newFakeN8N(t)
	f.failing = "Daily report"
	dir := workflowFolder(t, map[string]string{"a.json": reportWithID, "b.json": reportNoID})
	var out strings.Builder
	err := api.importWorkflows(context.Background(), dir, &out)
	if err == nil || !strings.Contains(err.Error(), "a.json") || !strings.Contains(err.Error(), "Workflow is invalid") {
		t.Fatalf("err = %v", err)
	}
	if out.String() != "n8n: imported workflow \"Weekly report\"\n" {
		t.Errorf("output = %q", out.String())
	}
}

func TestImportWorkflowsFailsWhenTheLoginIsRefused(t *testing.T) {
	_, api := newFakeN8N(t)
	api.password = "Other-pass1"
	err := api.importWorkflows(context.Background(), workflowFolder(t, map[string]string{"a.json": reportWithID}), &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "devstack down") {
		t.Errorf("err = %v", err)
	}
}
