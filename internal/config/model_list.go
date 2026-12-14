package config

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// ModelEntry is one entry of litellm's model_list: the model LiteLLM routes
// under Name. APIKeyEnv names the environment variable that holds the API key;
// the key itself is never part of the config.
type ModelEntry struct {
	Name      string `yaml:"name"`
	Model     string `yaml:"model"`
	APIKeyEnv string `yaml:"api_key_env,omitempty"`
	APIBase   string `yaml:"api_base,omitempty"`
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// modelKeys are the keys of a model_list entry.
var modelKeys = []string{"name", "model", "api_key_env", "api_base"}

// modelList returns the configured model_list of service, which only litellm
// supports, validated; nil when the key was not written.
func (o Override) modelList(service string) ([]ModelEntry, error) {
	if o.ModelList.Kind == 0 {
		return nil, nil
	}
	if service != "litellm" {
		return nil, fmt.Errorf("%s: model_list is only supported for litellm", service)
	}
	var raw []map[string]any
	if o.ModelList.Tag != "!!null" {
		if err := o.ModelList.Decode(&raw); err != nil {
			return nil, fmt.Errorf("litellm: model_list must be a list of entries with name and model")
		}
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("litellm: model_list must not be empty: list entries with name and model, or remove the key")
	}
	var out []ModelEntry
	for i, m := range raw {
		str := func(key string) (value string, present bool, err error) {
			v, present := m[key]
			if !present || v == nil {
				return "", present, nil
			}
			s, ok := v.(string)
			if !ok {
				return "", true, fmt.Errorf("%s must be a string", key)
			}
			return s, true, nil
		}
		label := func(e ModelEntry) string {
			if e.Name != "" {
				return fmt.Sprintf("litellm: model_list entry %d (%q)", i+1, e.Name)
			}
			return fmt.Sprintf("litellm: model_list entry %d", i+1)
		}
		for k := range m {
			if !slices.Contains(modelKeys, k) {
				return nil, fmt.Errorf("litellm: model_list entry %d: unknown key %q (valid: %s)", i+1, k, strings.Join(modelKeys, ", "))
			}
		}
		var e ModelEntry
		var keyEnvSet, baseSet bool
		for _, f := range []struct {
			key     string
			value   *string
			present *bool
		}{{"name", &e.Name, new(bool)}, {"model", &e.Model, new(bool)}, {"api_key_env", &e.APIKeyEnv, &keyEnvSet}, {"api_base", &e.APIBase, &baseSet}} {
			v, present, err := str(f.key)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", label(e), err)
			}
			*f.value, *f.present = v, present
		}
		switch {
		case e.Name == "":
			return nil, fmt.Errorf("litellm: model_list entry %d: name is required", i+1)
		case e.Model == "":
			return nil, fmt.Errorf("%s: model is required", label(e))
		case strings.HasPrefix(e.Name, "ollama/"):
			return nil, fmt.Errorf("%s: name %q must not start with \"ollama/\": that prefix is routed to Ollama", label(e), e.Name)
		case slices.ContainsFunc(out, func(o ModelEntry) bool { return o.Name == e.Name }):
			return nil, fmt.Errorf("%s: name %q is used twice", label(e), e.Name)
		case keyEnvSet && !envName.MatchString(e.APIKeyEnv):
			return nil, fmt.Errorf("%s: api_key_env %q is not a valid variable name (letters, digits and underscores, not starting with a digit)", label(e), e.APIKeyEnv)
		case baseSet && !httpURL(e.APIBase):
			return nil, fmt.Errorf("%s: api_base %q must be an http:// or https:// URL", label(e), e.APIBase)
		}
		out = append(out, e)
	}
	return out, nil
}

// httpURL reports whether s is an http or https URL with a host.
func httpURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// checkModelLists checks the litellm of rs against the ollama of rs, if any.
func checkModelLists(rs []Resolved) error {
	var ollama *Resolved
	for i := range rs {
		if rs[i].Service.Name == "ollama" {
			ollama = &rs[i]
		}
	}
	if ollama == nil {
		return nil
	}
	for _, r := range rs {
		if r.Service.Name == "litellm" {
			if err := CheckModelList(r, *ollama); err != nil {
				return err
			}
		}
	}
	return nil
}

// CheckModelList fails when an entry of litellm's model_list is named like a
// model in ollama's list: both would be routed under the same name.
func CheckModelList(litellm, ollama Resolved) error {
	for _, e := range litellm.ModelList {
		if slices.Contains(ollama.Values.Models, e.Name) {
			return fmt.Errorf("litellm: model_list name %q is a model of ollama: rename the entry or drop the model from ollama's models", e.Name)
		}
	}
	return nil
}
