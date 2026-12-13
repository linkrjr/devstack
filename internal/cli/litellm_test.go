package cli

import (
	"strings"
	"testing"
)

func TestListShowsLiteLLMWithVersionNoHostPortTheProxyHostnameAndADescription(t *testing.T) {
	_, out, _ := run("list")
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || f[0] != "litellm" {
			continue
		}
		if f[1] != "v1.113.4" || f[2] != "-" || f[3] != "litellm.<project>.localhost" || len(f) < 5 {
			t.Errorf("litellm line = %q, want version v1.113.4, ports -, host litellm.<project>.localhost and a description", line)
		}
		return
	}
	t.Errorf("list has no litellm line:\n%s", out)
}

func TestEnvPrintsLiteLLMURLOpenAIBaseURLAndTheMasterKeyAsTheOpenAIKey(t *testing.T) {
	inProjectWithContainers(t, healthy("litellm"))
	want := "LITELLM_URL=http://litellm." + label(t) + ".localhost\n" +
		"OPENAI_BASE_URL=http://litellm." + label(t) + ".localhost/v1\n" +
		"OPENAI_API_KEY=sk-devstack\n"
	if code, out, _ := run("env"); code != 0 || out != want {
		t.Errorf("code=%d out=%q, want %q", code, out, want)
	}
}

func TestEnvPrintsAConfiguredLiteLLMMasterKey(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t, healthy("litellm")), "services:\n  litellm:\n    credentials:\n      master_key: sk-mine\n")
	if _, out, _ := run("env"); !strings.Contains(out, "OPENAI_API_KEY=sk-mine\n") {
		t.Errorf("out = %q", out)
	}
}

func TestStatusShowsLiteLLMsAPIURLOpenAIBaseURLMasterKeyAndNoModelsYet(t *testing.T) {
	inProjectWithContainers(t, healthy("litellm"))
	_, out, _ := run("status")
	for _, want := range []string{
		"litellm (running)",
		"API: http://litellm." + label(t) + ".localhost",
		"OpenAI base URL: http://litellm." + label(t) + ".localhost/v1",
		"Master key: sk-devstack",
		"Models: none",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("status lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Admin UI") {
		t.Errorf("status shows an admin UI for litellm without a database:\n%s", out)
	}
}

func TestUpPrintsLiteLLMsAPIURLOpenAIBaseURLAndMasterKey(t *testing.T) {
	inProject(t, "services:\n  litellm:\n    credentials:\n      master_key: sk-mine\n")
	code, out, errOut := run("up")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	for _, want := range []string{"API: http://litellm.", "OpenAI base URL: http://litellm.", "/v1", "Master key: sk-mine"} {
		if !strings.Contains(out, want) {
			t.Errorf("up output lacks %q:\n%s", want, out)
		}
	}
}

func TestUpRejectsALiteLLMMasterKeyWithoutTheSkPrefixBeforeStartingAnything(t *testing.T) {
	call := inProject(t, "services:\n  litellm:\n    credentials:\n      master_key: nope\n")
	code, _, errOut := run("up")
	if code != 1 || !strings.HasPrefix(errOut, "devstack: invalid ") || !strings.Contains(errOut, `must start with "sk-"`) {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
	if len(call.names) != 0 {
		t.Errorf("started %v despite the invalid key", call.names)
	}
}

func TestProjectComposeGivesTheAppTheLiteLLMKeysThroughTheProxyHostnameOnPort80(t *testing.T) {
	f, _ := composeFor(t, healthy("litellm"))
	host := "http://litellm." + label(t) + ".localhost"
	want := map[string]string{"LITELLM_URL": host, "OPENAI_BASE_URL": host + "/v1", "OPENAI_API_KEY": "sk-devstack"}
	for k, v := range want {
		if got := f.Services.App.Environment[k]; got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestProjectComposeHasTheSameLiteLLMKeysAsEnv(t *testing.T) {
	f, _ := composeFor(t, healthy("litellm"))
	_, envOut, _ := run("env")
	for _, line := range strings.Split(strings.TrimSpace(envOut), "\n") {
		key, _, _ := strings.Cut(line, "=")
		if _, ok := f.Services.App.Environment[key]; !ok {
			t.Errorf("compose environment lacks %s printed by env", key)
		}
	}
}
