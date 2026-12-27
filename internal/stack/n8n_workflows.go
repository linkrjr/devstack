package stack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/linkrjr/infrastructure/internal/config"
)

// ImportN8NWorkflows imports into the n8n n8n (exposed, its owner login set)
// each workflow of the .json files directly in n8n.Workflows that n8n has no
// workflow for, inactive, printing a line per workflow imported. A workflow is
// there when n8n has one with the file's id, or without an id with its name. It
// never changes a workflow n8n has. A file that cannot be imported does not stop
// the others; the error names each such file.
func (s Stack) ImportN8NWorkflows(ctx context.Context, n8n config.Resolved, progress io.Writer) error {
	if n8n.Workflows == "" {
		return nil
	}
	api, err := newN8NAPI(n8n)
	if err != nil {
		return err
	}
	return api.importWorkflows(ctx, n8n.Workflows, progress)
}

// n8nWorkflow is a workflow file: the fields n8n takes when creating one.
type n8nWorkflow struct {
	file, id, name string
	body           map[string]any
}

// readWorkflows parses the .json files directly in dir, in file name order.
// Files that are not n8n workflows are returned as errors naming the file.
func readWorkflows(dir string) (ok []n8nWorkflow, bad []error, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("n8n: cannot read the workflows folder: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			continue
		}
		w, err := readWorkflow(filepath.Join(dir, e.Name()))
		if err != nil {
			bad = append(bad, fmt.Errorf("n8n: cannot import workflow file %s: %w", e.Name(), err))
			continue
		}
		ok = append(ok, w)
	}
	return ok, bad, nil
}

func readWorkflow(path string) (n8nWorkflow, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return n8nWorkflow{}, err
	}
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) {
			return n8nWorkflow{}, errors.New("not an n8n workflow: the file is not a JSON object")
		}
		return n8nWorkflow{}, fmt.Errorf("not valid JSON: %w", err)
	}
	name, _ := file["name"].(string)
	_, nodes := file["nodes"].([]any)
	_, connections := file["connections"].(map[string]any)
	switch {
	case !nodes || !connections:
		return n8nWorkflow{}, errors.New("not an n8n workflow: it needs `nodes` and `connections`")
	case strings.TrimSpace(name) == "":
		return n8nWorkflow{}, errors.New("not an n8n workflow: it needs a `name`")
	}
	w := n8nWorkflow{file: filepath.Base(path), name: name, body: map[string]any{"active": false}}
	if id, set := file["id"]; set && id != nil {
		s, isString := id.(string)
		if !isString || s == "" {
			return n8nWorkflow{}, errors.New("not an n8n workflow: `id` must be a string")
		}
		w.id, w.body["id"] = s, s
	}
	// What n8n takes when it creates a workflow; tags, owners and the like belong to the instance the file came from.
	for _, k := range []string{"name", "nodes", "connections", "settings", "staticData", "pinData", "meta"} {
		if v, set := file[k]; set && v != nil {
			w.body[k] = v
		}
	}
	return w, nil
}

// importWorkflows is ImportN8NWorkflows once the endpoint is known.
func (a n8nAPI) importWorkflows(ctx context.Context, dir string, progress io.Writer) error {
	workflows, bad, err := readWorkflows(dir)
	if err != nil {
		return err
	}
	if len(workflows) > 0 {
		failed, err := a.importReadWorkflows(ctx, workflows, progress)
		if err != nil {
			return errors.Join(append(bad, err)...)
		}
		bad = append(bad, failed...)
	}
	return errors.Join(bad...)
}

// importReadWorkflows imports the workflows n8n lacks; failures of one
// workflow are returned, the rest still imported, anything else is err.
func (a n8nAPI) importReadWorkflows(ctx context.Context, workflows []n8nWorkflow, progress io.Writer) (failed []error, err error) {
	c, err := a.login(ctx)
	if err != nil {
		return nil, fmt.Errorf("n8n: cannot import workflows: %w", err)
	}
	ids, names, err := c.workflows(ctx)
	if err != nil {
		return nil, fmt.Errorf("n8n: cannot list its workflows: %w", err)
	}
	for _, w := range workflows {
		if (w.id != "" && ids[w.id]) || (w.id == "" && names[w.name]) {
			continue
		}
		if _, _, err := c.do(ctx, http.MethodPost, "/rest/workflows", w.body); err != nil {
			failed = append(failed, fmt.Errorf("n8n: cannot import workflow file %s: %w", w.file, err))
			continue
		}
		if w.id != "" {
			ids[w.id] = true
		}
		names[w.name] = true
		fmt.Fprintf(progress, "n8n: imported workflow %q\n", w.name)
	}
	return failed, nil
}

// workflowPage is how many workflows are asked for at a time.
const workflowPage = 100

// workflows are the ids and the names of every workflow n8n has.
func (c *n8nClient) workflows(ctx context.Context) (ids, names map[string]bool, err error) {
	ids, names = map[string]bool{}, map[string]bool{}
	for skip := 0; ; skip += workflowPage {
		body, _, err := c.do(ctx, http.MethodGet, "/rest/workflows?take="+strconv.Itoa(workflowPage)+"&skip="+strconv.Itoa(skip), nil)
		if err != nil {
			return nil, nil, err
		}
		var page struct {
			Count int
			Data  []struct{ ID, Name string }
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, nil, fmt.Errorf("cannot read the workflow list: %w", err)
		}
		for _, w := range page.Data {
			ids[w.ID], names[w.Name] = true, true
		}
		if len(page.Data) == 0 || skip+len(page.Data) >= page.Count {
			return ids, names, nil
		}
	}
}
