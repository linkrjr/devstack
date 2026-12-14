package stack

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
)

// liteLLMSettings is the litellm_settings of the config litellm is created with.
func liteLLMSettings(t *testing.T, specs ...config.Resolved) (settings map[string]any, present bool) {
	t.Helper()
	var cfg struct {
		Settings map[string]any `json:"litellm_settings"`
	}
	raw := definition(t, "p", specs...).Services["litellm"].Environment[catalog.LiteLLMConfigEnv]
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("config %q: %v", raw, err)
	}
	return cfg.Settings, strings.Contains(raw, "litellm_settings")
}

func cachingLiteLLM(t *testing.T) config.Resolved {
	sp := spec(t, "litellm")
	sp.Cache = true
	return sp
}

func TestLiteLLMWithCacheCachesInTheRedisOfTheStackAtItsNetworkNameAndPort(t *testing.T) {
	got, _ := liteLLMSettings(t, cachingLiteLLM(t), spec(t, "redis"))
	want := map[string]any{
		"cache":        true,
		"cache_params": map[string]any{"type": "redis", "host": "redis", "port": float64(6379)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("litellm_settings = %v, want %v", got, want)
	}
}

func TestLiteLLMWithoutCacheHasNoCacheSettings(t *testing.T) {
	if got, present := liteLLMSettings(t, spec(t, "litellm"), spec(t, "redis")); present {
		t.Errorf("litellm_settings = %v, want none: redis in the stack does not turn the cache on", got)
	}
}

func TestDefinitionRecordsTheCacheInLiteLLMsSettingsLabel(t *testing.T) {
	f := definition(t, "p", cachingLiteLLM(t), spec(t, "redis"))
	if got := f.Services["litellm"].Labels[settingsLabel]; !strings.Contains(got, `"cache":true`) {
		t.Errorf("settings label = %q", got)
	}
	f = definition(t, "p", spec(t, "litellm"))
	if got := f.Services["litellm"].Labels[settingsLabel]; strings.Contains(got, "cache") {
		t.Errorf("settings label = %q, want no cache", got)
	}
}

func TestUpFailsBeforeStartingAnythingNamingRedisWhenCacheHasNoRedis(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{nil, healthy("litellm")}}
	_, err := up(t, f, time.Second, cachingLiteLLM(t))
	if err == nil {
		t.Fatal("up succeeded")
	}
	for _, want := range []string{"redis", "cache", "litellm"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if f.upCalls() != 0 || f.callsWith("pull") != 0 {
		t.Errorf("up started something before failing: %v", f.calls)
	}
}

func TestUpAcceptsCacheWhenRedisIsBeingStartedOrAlreadyRunning(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{nil, healthy("litellm", "redis")}}
	if _, err := up(t, f, time.Second, cachingLiteLLM(t), resolved(t, "redis", nil)); err != nil {
		t.Errorf("redis being started: %v", err)
	}
	f = &fakeDocker{snapshots: [][]Container{healthy("redis"), healthy("litellm", "redis")}}
	if _, err := up(t, f, time.Second, cachingLiteLLM(t)); err != nil {
		t.Errorf("redis already running: %v", err)
	}
}

func TestUpFailsForCacheWhenRedisExistsButIsStopped(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{{{Service: "redis", State: "exited"}}}}
	if _, err := up(t, f, time.Second, cachingLiteLLM(t)); err == nil || !strings.Contains(err.Error(), "redis") || f.upCalls() != 0 {
		t.Errorf("err = %v, ups = %d", err, f.upCalls())
	}
}

func TestUpDoesNotRequireRedisWithoutCache(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{nil, healthy("litellm")}}
	if _, err := up(t, f, time.Second, spec(t, "litellm")); err != nil {
		t.Errorf("err = %v", err)
	}
}

func TestUpStillFailsNamingRedisForCacheWhenLiteLLMAlreadyExistsAndRedisIsNotInTheStack(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("litellm")}}
	_, err := up(t, f, time.Second, cachingLiteLLM(t))
	if err == nil || !strings.Contains(err.Error(), "redis") || !strings.Contains(err.Error(), "cache") {
		t.Errorf("err = %v, want one naming redis and cache", err)
	}
	if f.upCalls() != 0 {
		t.Errorf("up started something: %v", f.calls)
	}
}
