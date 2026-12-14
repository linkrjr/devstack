package stack

import (
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
)

// lgtmSpec is lgtm with its proxy URLs set, which its Grafana root URL needs.
func lgtmSpec(t *testing.T) config.Resolved {
	sp := spec(t, "lgtm")
	sp.Expose("p", 80)
	return sp
}

func tracingEnv(env map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range env {
		if strings.HasPrefix(k, "OTEL_") {
			out[k] = v
		}
	}
	return out
}

func TestLiteLLMSendsTracesToLGTMOnTheStackNetworkWhenLGTMIsBeingStarted(t *testing.T) {
	f := definition(t, "p", spec(t, "litellm"), lgtmSpec(t))
	svc := f.Services["litellm"]
	got, _ := liteLLMSettings(t, spec(t, "litellm"), lgtmSpec(t))
	if cbs, _ := got["callbacks"].([]any); len(cbs) != 1 || cbs[0] != "otel" {
		t.Errorf("litellm_settings = %v, want the otel callback", got)
	}
	want := map[string]string{
		"OTEL_EXPORTER": "otlp_http", "OTEL_ENDPOINT": "http://lgtm:4318/v1/traces", "OTEL_SERVICE_NAME": "litellm",
	}
	if env := tracingEnv(svc.Environment); len(env) != len(want) || env["OTEL_EXPORTER"] != want["OTEL_EXPORTER"] ||
		env["OTEL_ENDPOINT"] != want["OTEL_ENDPOINT"] || env["OTEL_SERVICE_NAME"] != want["OTEL_SERVICE_NAME"] {
		t.Errorf("OTEL env = %v, want %v", env, want)
	}
}

func TestLiteLLMSendsTracesToTheContainerPortWhateverTheHostPortOfLGTM(t *testing.T) {
	lg := lgtmSpec(t)
	lg.Values.Port["otlp_http"] = 14318
	env := definition(t, "p", spec(t, "litellm"), lg).Services["litellm"].Environment
	if env["OTEL_ENDPOINT"] != "http://lgtm:4318/v1/traces" {
		t.Errorf("OTEL_ENDPOINT = %q", env["OTEL_ENDPOINT"])
	}
}

func TestLiteLLMSendsTracesToAnAlreadyRunningLGTM(t *testing.T) {
	ll := spec(t, "litellm")
	ll.Traces = true // set by the caller for an lgtm that runs but is not being started
	f := definition(t, "p", ll)
	if env := tracingEnv(f.Services["litellm"].Environment); env["OTEL_ENDPOINT"] != "http://lgtm:4318/v1/traces" {
		t.Errorf("OTEL env = %v", env)
	}
}

func TestLiteLLMSendsNoTelemetryWithoutLGTM(t *testing.T) {
	svc := definition(t, "p", spec(t, "litellm"), spec(t, "redis")).Services["litellm"]
	if env := tracingEnv(svc.Environment); len(env) != 0 {
		t.Errorf("OTEL env = %v, want none", env)
	}
	raw := svc.Environment[catalog.LiteLLMConfigEnv]
	if strings.Contains(raw, "otel") || strings.Contains(raw, "callbacks") || strings.Contains(raw, "litellm_settings") {
		t.Errorf("the config holds telemetry settings: %s", raw)
	}
	if strings.Contains(svc.Labels[settingsLabel], "traces") {
		t.Errorf("settings label = %q", svc.Labels[settingsLabel])
	}
}

func TestLiteLLMTracesAndCacheShareTheSettings(t *testing.T) {
	ll := cachingLiteLLM(t)
	got, _ := liteLLMSettings(t, ll, spec(t, "redis"), lgtmSpec(t))
	if got["cache"] != true || got["callbacks"] == nil || got["cache_params"] == nil {
		t.Errorf("litellm_settings = %v, want cache and the otel callback", got)
	}
}

func TestDefinitionRecordsTracesInLiteLLMsSettingsLabelWhenLGTMIsInTheStack(t *testing.T) {
	f := definition(t, "p", spec(t, "litellm"), lgtmSpec(t))
	if got := f.Services["litellm"].Labels[settingsLabel]; !strings.Contains(got, `"traces":true`) {
		t.Errorf("settings label = %q", got)
	}
}
