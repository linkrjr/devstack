package config

import (
	"reflect"
	"strings"
	"testing"
)

const validModelList = `services:
  litellm:
    model_list:
      - name: claude
        model: anthropic/claude-sonnet-5-5
        api_key_env: ANTHROPIC_API_KEY
      - name: local-lmstudio
        model: openai/qwen3
        api_base: http://host.docker.internal:1234/v1
      - name: plain
        model: openai/gpt-5
`

func TestResolveReadsTheModelListEntriesOfLiteLLM(t *testing.T) {
	got, err := resolveFile(t, validModelList)
	if err != nil {
		t.Fatal(err)
	}
	want := []ModelEntry{
		{Name: "claude", Model: "anthropic/claude-sonnet-5-5", APIKeyEnv: "ANTHROPIC_API_KEY"},
		{Name: "local-lmstudio", Model: "openai/qwen3", APIBase: "http://host.docker.internal:1234/v1"},
		{Name: "plain", Model: "openai/gpt-5"},
	}
	if !reflect.DeepEqual(got[0].ModelList, want) {
		t.Errorf("model_list = %+v, want %+v", got[0].ModelList, want)
	}
}

func TestResolveAppliesTheModelListToLiteLLMNamedOnTheCommandLine(t *testing.T) {
	got, err := resolveFile(t, validModelList, "litellm")
	if err != nil || len(got[0].ModelList) != 3 {
		t.Errorf("got %+v, %v; want the 3 entries", got, err)
	}
}

func TestResolveLiteLLMWithoutAModelListHasNone(t *testing.T) {
	got, err := Resolve([]string{"litellm"}, nil)
	if err != nil || got[0].ModelList != nil {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestResolveRejectsAnInvalidModelListNamingTheProblem(t *testing.T) {
	entry := func(lines ...string) string {
		return "services:\n  litellm:\n    model_list:\n" + strings.Join(lines, "\n") + "\n"
	}
	tests := map[string]struct{ body, want string }{
		"empty list":          {"services:\n  litellm:\n    model_list: []\n", "model_list must not be empty"},
		"null list":           {"services:\n  litellm:\n    model_list:\n", "model_list must not be empty"},
		"not a list":          {"services:\n  litellm:\n    model_list: nope\n", "model_list must be a list"},
		"missing name":        {entry("      - model: openai/x"), "entry 1: name is required"},
		"empty name":          {entry(`      - name: ""`, "        model: openai/x"), "entry 1: name is required"},
		"missing model":       {entry("      - name: a"), `entry 1 ("a"): model is required`},
		"empty model":         {entry("      - name: a", `        model: ""`), `entry 1 ("a"): model is required`},
		"duplicate name":      {entry("      - {name: a, model: openai/x}", "      - {name: a, model: openai/y}"), `name "a" is used twice`},
		"ollama prefix":       {entry("      - {name: ollama/x, model: openai/x}"), `name "ollama/x" must not start with "ollama/"`},
		"api_key_env digit":   {entry("      - {name: a, model: openai/x, api_key_env: 1KEY}"), `api_key_env "1KEY" is not a valid variable name`},
		"api_key_env dash":    {entry("      - {name: a, model: openai/x, api_key_env: MY-KEY}"), `api_key_env "MY-KEY" is not a valid variable name`},
		"api_key_env empty":   {entry("      - {name: a, model: openai/x, api_key_env: \"\"}"), `api_key_env "" is not a valid variable name`},
		"api_base not a URL":  {entry("      - {name: a, model: openai/x, api_base: localhost:1234}"), `api_base "localhost:1234" must be an http:// or https:// URL`},
		"api_base ftp":        {entry("      - {name: a, model: openai/x, api_base: ftp://h/v1}"), `api_base "ftp://h/v1" must be an http:// or https:// URL`},
		"api_base no host":    {entry("      - {name: a, model: openai/x, api_base: \"http://\"}"), `must be an http:// or https:// URL`},
		"other key":           {entry("      - {name: a, model: openai/x, temperature: 1}"), `unknown key "temperature"`},
		"entry not a mapping": {entry("      - nope"), "model_list must be a list of entries"},
		"name not a string":   {entry("      - {name: [a], model: openai/x}"), "name must be a string"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := resolveFile(t, tt.body)
			if err == nil || !strings.Contains(err.Error(), "litellm: model_list") || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want a litellm model_list error containing %q", err, tt.want)
			}
		})
	}
}

func TestResolveRejectsAModelListOnAnyServiceButLiteLLM(t *testing.T) {
	_, err := resolveFile(t, "services:\n  redis:\n    model_list:\n      - {name: a, model: openai/x}\n")
	if err == nil || !strings.Contains(err.Error(), "redis: model_list is only supported for litellm") {
		t.Errorf("err = %v", err)
	}
}

func TestResolveRejectsAModelListNameThatIsAModelOfOllamaInTheStack(t *testing.T) {
	body := "services:\n  ollama:\n    models: [llama3.2, qwen3]\n  litellm:\n    model_list:\n      - {name: qwen3, model: openai/x}\n"
	_, err := resolveFile(t, body)
	if err == nil || !strings.Contains(err.Error(), `litellm: model_list name "qwen3" is a model of ollama`) {
		t.Errorf("err = %v, want the collision with ollama's models named", err)
	}
}

func TestResolveRejectsAModelListNameThatIsADefaultModelOfOllamaInTheStack(t *testing.T) {
	body := "services:\n  ollama:\n  litellm:\n    model_list:\n      - {name: llama3.2, model: openai/x}\n"
	if _, err := resolveFile(t, body); err == nil || !strings.Contains(err.Error(), `"llama3.2" is a model of ollama`) {
		t.Errorf("err = %v", err)
	}
}

func TestResolveAcceptsAModelListNameThatIsAnOllamaModelWhenOllamaIsNotInTheStack(t *testing.T) {
	body := "services:\n  ollama:\n    models: [qwen3]\n  litellm:\n    model_list:\n      - {name: qwen3, model: openai/x}\n"
	if _, err := resolveFile(t, body, "litellm"); err != nil {
		t.Errorf("err = %v, want none: ollama is not among the selected services", err)
	}
}

func TestCheckModelListNamesAgainstTheRunningOllama(t *testing.T) {
	got, err := resolveFile(t, "services:\n  ollama:\n    models: [qwen3]\n  litellm:\n    model_list:\n      - {name: qwen3, model: openai/x}\n", "litellm", "ollama")
	if err == nil {
		t.Fatalf("got %+v, want the collision", got)
	}
	ll, _ := resolveFile(t, "services:\n  litellm:\n    model_list:\n      - {name: qwen3, model: openai/x}\n", "litellm")
	ol, _ := Resolve([]string{"ollama"}, nil)
	ol[0].Values.Models = []string{"qwen3"}
	if err := CheckModelList(ll[0], ol[0]); err == nil || !strings.Contains(err.Error(), `"qwen3" is a model of ollama`) {
		t.Errorf("CheckModelList = %v", err)
	}
	ol[0].Values.Models = []string{"other"}
	if err := CheckModelList(ll[0], ol[0]); err != nil {
		t.Errorf("CheckModelList = %v, want none", err)
	}
}

func TestMarshalWritesTheModelListWithoutAnyKeyValue(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-secret-value")
	rs, err := resolveFile(t, validModelList)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Marshal(rs)
	if err != nil {
		t.Fatal(err)
	}
	out := string(b)
	for _, want := range []string{"model_list:", "name: claude", "model: anthropic/claude-sonnet-5-5", "api_key_env: ANTHROPIC_API_KEY", "api_base: http://host.docker.internal:1234/v1"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "secret-value") {
		t.Errorf("output holds a key value:\n%s", out)
	}
}

func TestMarshalOutputWithAModelListResolvesToTheSameEntries(t *testing.T) {
	rs, err := resolveFile(t, validModelList)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Marshal(rs)
	if err != nil {
		t.Fatal(err)
	}
	again, err := resolveFile(t, string(b))
	if err != nil {
		t.Fatalf("written file does not load: %v\n%s", err, b)
	}
	if !reflect.DeepEqual(again[0].ModelList, rs[0].ModelList) {
		t.Errorf("entries = %+v, want %+v", again[0].ModelList, rs[0].ModelList)
	}
}

func TestMarshalWritesNoModelListForLiteLLMWithout(t *testing.T) {
	rs, _ := Resolve([]string{"litellm"}, nil)
	b, _ := Marshal(rs)
	if strings.Contains(string(b), "model_list") {
		t.Errorf("output = %s", b)
	}
}
