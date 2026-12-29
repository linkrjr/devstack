package stack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/linkrjr/infrastructure/internal/config"
)

// ImportActivepiecesFlows imports into the Activepieces ap (exposed, its admin
// login set) each flow of the .json files directly in ap.Workflows (the flows
// folder) that the admin's project has no flow of the same display name for,
// disabled, printing a line per flow imported. It never changes a flow the
// project has. A file that cannot be imported does not stop the others; the
// error names each such file.
func (s Stack) ImportActivepiecesFlows(ctx context.Context, ap config.Resolved, progress io.Writer) error {
	if ap.Workflows == "" {
		return nil
	}
	api, err := newActivepiecesAPI(ap)
	if err != nil {
		return err
	}
	return api.importFlows(ctx, ap.Workflows, progress)
}

// apFlow is one flow of a flow export file: what Activepieces takes when a flow
// is imported into a new flow.
type apFlow struct {
	file, name string
	// oldExternalID is the export's flow id for steps that refer to the flow
	// itself; the new flow has its own.
	oldExternalID string
	request       map[string]any
}

// readFlows parses the .json files directly in dir, in file name order. Files
// that are not flow exports are returned as errors naming the file.
func readFlows(dir string) (ok []apFlow, bad []error, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("activepieces: cannot read the flows folder: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			continue
		}
		flows, err := readFlowFile(filepath.Join(dir, e.Name()))
		if err != nil {
			bad = append(bad, fmt.Errorf("activepieces: cannot import flow file %s: %w", e.Name(), err))
			continue
		}
		ok = append(ok, flows...)
	}
	return ok, bad, nil
}

// readFlowFile parses a flow export, the template Activepieces' Export writes:
// its `flows` list holds the flows, each with a display name and a trigger.
func readFlowFile(path string) ([]apFlow, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) {
			return nil, errors.New("not an Activepieces flow export: the file is not a JSON object")
		}
		return nil, fmt.Errorf("not valid JSON: %w", err)
	}
	list, _ := file["flows"].([]any)
	if len(list) == 0 {
		return nil, errors.New("not an Activepieces flow export: it needs a non-empty `flows` list")
	}
	meta, _ := file["metadata"].(map[string]any)
	oldID, _ := meta["externalId"].(string)
	var out []apFlow
	for i, item := range list {
		f, _ := item.(map[string]any)
		name, _ := f["displayName"].(string)
		trigger, _ := f["trigger"].(map[string]any)
		switch {
		case f == nil:
			return nil, fmt.Errorf("not an Activepieces flow export: flows[%d] is not an object", i)
		case strings.TrimSpace(name) == "":
			return nil, fmt.Errorf("not an Activepieces flow export: flows[%d] needs a `displayName`", i)
		case trigger == nil:
			return nil, fmt.Errorf("not an Activepieces flow export: flows[%d] needs a `trigger`", i)
		}
		req := map[string]any{"displayName": name, "trigger": trigger}
		for _, k := range []string{"schemaVersion", "notes"} {
			if v, set := f[k]; set && v != nil {
				req[k] = v
			}
		}
		out = append(out, apFlow{file: filepath.Base(path), name: name, oldExternalID: oldID, request: req})
	}
	return out, nil
}

// importFlows is ImportActivepiecesFlows once the endpoint is known.
func (a apAPI) importFlows(ctx context.Context, dir string, progress io.Writer) error {
	flows, bad, err := readFlows(dir)
	if err != nil {
		return err
	}
	if len(flows) > 0 {
		failed, err := a.importReadFlows(ctx, flows, progress)
		if err != nil {
			return errors.Join(append(bad, err)...)
		}
		bad = append(bad, failed...)
	}
	return errors.Join(bad...)
}

// importReadFlows imports the flows the project lacks; the failure of one flow
// is returned, the rest still imported, anything else is err.
func (a apAPI) importReadFlows(ctx context.Context, flows []apFlow, progress io.Writer) (failed []error, err error) {
	c, err := a.login(ctx)
	if err != nil {
		return nil, fmt.Errorf("activepieces: cannot import flows: %w", err)
	}
	names, err := c.flowNames(ctx)
	if err != nil {
		return nil, fmt.Errorf("activepieces: cannot list its flows: %w", err)
	}
	for _, f := range flows {
		if names[f.name] {
			continue
		}
		if err := c.importFlow(ctx, f); err != nil {
			failed = append(failed, fmt.Errorf("activepieces: cannot import flow file %s: %w", f.file, err))
			continue
		}
		names[f.name] = true
		fmt.Fprintf(progress, "activepieces: imported flow %q\n", f.name)
	}
	return failed, nil
}

// importFlow creates the flow, then fills it with the export's trigger and steps,
// as Activepieces' own import does. A flow stays disabled: nothing publishes it.
// When filling it fails the empty flow is deleted again, since it would count as
// present and the flow would never be retried.
func (c *apClient) importFlow(ctx context.Context, f apFlow) error {
	body, _, err := c.do(ctx, http.MethodPost, "/api/v1/flows", map[string]any{"displayName": f.name, "projectId": c.projectID})
	if err != nil {
		return err
	}
	var created struct{ ID, ExternalID string }
	if err := json.Unmarshal(body, &created); err != nil || created.ID == "" {
		return errors.New("Activepieces answered without the new flow's id")
	}
	req := f.request
	if f.oldExternalID != "" && created.ExternalID != "" {
		// The steps that name the flow they are in name the exported flow; point them at this one.
		raw, _ := json.Marshal(req["trigger"])
		var trigger any
		_ = json.Unmarshal([]byte(strings.ReplaceAll(string(raw), f.oldExternalID, created.ExternalID)), &trigger)
		req = map[string]any{}
		for k, v := range f.request {
			req[k] = v
		}
		req["trigger"] = trigger
	}
	if _, _, err := c.do(ctx, http.MethodPost, "/api/v1/flows/"+url.PathEscape(created.ID), map[string]any{"type": "IMPORT_FLOW", "request": req}); err != nil {
		_, _, _ = c.do(ctx, http.MethodDelete, "/api/v1/flows/"+url.PathEscape(created.ID), nil)
		return err
	}
	return nil
}

// flowPage is how many flows are asked for at a time.
const flowPage = 100

// flowNames are the display names of every flow of the admin's project.
func (c *apClient) flowNames(ctx context.Context) (map[string]bool, error) {
	names := map[string]bool{}
	cursor := ""
	for {
		path := "/api/v1/flows?projectId=" + url.QueryEscape(c.projectID) + "&limit=" + strconv.Itoa(flowPage)
		if cursor != "" {
			path += "&cursor=" + url.QueryEscape(cursor)
		}
		body, _, err := c.do(ctx, http.MethodGet, path, nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			Data []struct {
				Version struct{ DisplayName string }
			}
			Next *string
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("cannot read the flow list: %w", err)
		}
		for _, f := range page.Data {
			names[f.Version.DisplayName] = true
		}
		if page.Next == nil || *page.Next == "" || len(page.Data) == 0 {
			return names, nil
		}
		cursor = *page.Next
	}
}
