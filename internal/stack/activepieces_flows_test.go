package stack

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// flowExport is a flow export file as Activepieces' Export writes it.
func flowExport(name, externalID string) string {
	return `{"name":"` + name + `","type":"SHARED","metadata":{"externalId":"` + externalID + `"},"status":"PUBLISHED","flows":[{"displayName":"` + name +
		`","trigger":{"name":"trigger","type":"EMPTY","settings":{"self":"` + externalID + `"}},"valid":true,"schemaVersion":"28","notes":[]}]}`
}

func flowsDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func flowEntry(name string) map[string]any {
	return map[string]any{"id": "old-" + name, "version": map[string]any{"displayName": name}}
}

func TestImportFlowsImportsEachFlowTheProjectLacksAndPrintsALineForEach(t *testing.T) { // AC26
	f, api := signedInFake(t)
	dir := flowsDir(t, map[string]string{"b.json": flowExport("Beta", "x2"), "a.json": flowExport("Alpha", "x1"), "notes.txt": "not json", "ignored.JSON.bak": "{"})
	if err := os.Mkdir(filepath.Join(dir, "sub.json"), 0o755); err != nil { // a folder named like a file
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub.json", "c.json"), []byte(flowExport("Nested", "x3")), 0o644); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := api.importFlows(context.Background(), dir, &out); err != nil {
		t.Fatal(err)
	}
	if want := "activepieces: imported flow \"Alpha\"\nactivepieces: imported flow \"Beta\"\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
	req := f.imported["flow1"]
	if req["displayName"] != "Alpha" || req["schemaVersion"] != "28" || req["trigger"] == nil || req["notes"] == nil {
		t.Errorf("import request = %v", req)
	}
	if len(f.flows) != 2 {
		t.Errorf("flows = %v", f.flows)
	}
}

func TestImportFlowsSkipsFlowsTheProjectHasWithoutChangingThemAndPrintsNothing(t *testing.T) { // AC27, AC26
	f, api := signedInFake(t)
	f.flows = []map[string]any{flowEntry("Alpha")}
	dir := flowsDir(t, map[string]string{"a.json": flowExport("Alpha", "x1")})
	var out strings.Builder
	if err := api.importFlows(context.Background(), dir, &out); err != nil || out.String() != "" {
		t.Fatalf("err=%v output=%q", err, out.String())
	}
	for _, r := range f.requests {
		if strings.HasPrefix(r, "POST /api/v1/flows") || strings.HasPrefix(r, "DELETE") {
			t.Errorf("request %q changes a flow", r)
		}
	}
}

func TestImportFlowsFindsPresentFlowsOnLaterPagesAndImportsTwoFilesWithOneNameOnce(t *testing.T) { // AC27
	f, api := signedInFake(t)
	f.pageSize = 2
	f.flows = []map[string]any{flowEntry("One"), flowEntry("Two"), flowEntry("Three")}
	dir := flowsDir(t, map[string]string{"1.json": flowExport("Three", "x"), "2.json": flowExport("New", "y"), "3.json": flowExport("New", "z")})
	var out strings.Builder
	if err := api.importFlows(context.Background(), dir, &out); err != nil {
		t.Fatal(err)
	}
	if want := "activepieces: imported flow \"New\"\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
}

func TestImportFlowsLeavesImportedFlowsDisabledAndPointsStepsAtTheNewFlow(t *testing.T) { // AC28
	f, api := signedInFake(t)
	dir := flowsDir(t, map[string]string{"a.json": flowExport("Alpha", "oldext")})
	if err := api.importFlows(context.Background(), dir, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	for _, r := range f.requests {
		if strings.Contains(r, "publish") || strings.Contains(r, "status") {
			t.Errorf("request %q publishes the flow", r)
		}
	}
	if f.flows[0]["status"] != "DISABLED" {
		t.Errorf("flow = %v", f.flows[0])
	}
	trigger, _ := json.Marshal(f.imported["flow1"]["trigger"])
	if strings.Contains(string(trigger), "oldext") || !strings.Contains(string(trigger), `"self":"ext1"`) {
		t.Errorf("trigger = %s", trigger)
	}
}

func TestImportFlowsReportsEachBadFileAfterImportingTheOthers(t *testing.T) { // AC29
	f, api := signedInFake(t)
	dir := flowsDir(t, map[string]string{
		"a-broken.json": `{"flows": [`,
		"b-list.json":   `[1,2]`,
		"c-n8n.json":    `{"name":"x","nodes":[],"connections":{}}`,
		"d-noname.json": `{"flows":[{"trigger":{}}]}`,
		"e-notrig.json": `{"flows":[{"displayName":"X"}]}`,
		"f-good.json":   flowExport("Good", "g"),
	})
	var out strings.Builder
	err := api.importFlows(context.Background(), dir, &out)
	if out.String() != "activepieces: imported flow \"Good\"\n" || len(f.flows) != 1 {
		t.Errorf("output = %q, flows = %v", out.String(), f.flows)
	}
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{
		"cannot import flow file a-broken.json: not valid JSON",
		"cannot import flow file b-list.json: not an Activepieces flow export: the file is not a JSON object",
		"cannot import flow file c-n8n.json: not an Activepieces flow export: it needs a non-empty `flows` list",
		"cannot import flow file d-noname.json: not an Activepieces flow export: flows[0] needs a `displayName`",
		"cannot import flow file e-notrig.json: not an Activepieces flow export: flows[0] needs a `trigger`",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q: %v", want, err)
		}
	}
}

func TestImportFlowsNamesTheFileAndTheReasonWhenActivepiecesRefusesAFlowAndRemovesTheEmptyFlow(t *testing.T) { // AC29
	f, api := signedInFake(t)
	f.importFailing = "Bad"
	dir := flowsDir(t, map[string]string{"a-bad.json": flowExport("Bad", "b"), "b-good.json": flowExport("Good", "g")})
	var out strings.Builder
	err := api.importFlows(context.Background(), dir, &out)
	if err == nil || !strings.Contains(err.Error(), "activepieces: cannot import flow file a-bad.json") || !strings.Contains(err.Error(), "FST_ERR_VALIDATION: body/request/trigger Invalid input") {
		t.Errorf("err = %v", err)
	}
	if out.String() != "activepieces: imported flow \"Good\"\n" {
		t.Errorf("output = %q", out.String())
	}
	// The empty flow is gone, or the next up would find the name present and never import it.
	if len(f.deleted) != 1 || len(f.flows) != 1 {
		t.Errorf("deleted = %v, flows = %v", f.deleted, f.flows)
	}
}

func TestImportFlowsDoesNothingForAFolderWithoutJSONFilesAndWithoutAFlowsFolder(t *testing.T) { // AC30
	f, api := signedInFake(t)
	var out strings.Builder
	if err := api.importFlows(context.Background(), flowsDir(t, map[string]string{"readme.md": "hi"}), &out); err != nil || out.String() != "" {
		t.Errorf("err=%v output=%q", err, out.String())
	}
	if len(f.requests) != 0 {
		t.Errorf("requests = %v", f.requests)
	}
	if err := api.importFlows(context.Background(), filepath.Join(t.TempDir(), "gone"), &out); err == nil || !strings.Contains(err.Error(), "activepieces: cannot read the flows folder") {
		t.Errorf("err = %v", err)
	}
}

func TestImportFlowsFailsWhenTheAdminCannotSignIn(t *testing.T) {
	_, api := signedInFake(t)
	api.password = "Wrong-pass1!"
	dir := flowsDir(t, map[string]string{"a.json": flowExport("Alpha", "x")})
	if err := api.importFlows(context.Background(), dir, &strings.Builder{}); err == nil || !strings.Contains(err.Error(), "activepieces: cannot import flows") {
		t.Errorf("err = %v", err)
	}
}
