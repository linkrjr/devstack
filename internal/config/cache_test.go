package config

import (
	"strings"
	"testing"
)

func TestResolveLiteLLMCacheIsOffByDefaultAndOnWhenTrue(t *testing.T) {
	for body, want := range map[string]bool{
		"services:\n  litellm:\n":                   false,
		"services:\n  litellm:\n    cache: false\n": false,
		"services:\n  litellm:\n    cache:\n":       false,
		"services:\n  litellm:\n    cache: true\n":  true,
	} {
		got, err := Resolve(nil, mustLoad(t, body))
		if err != nil || got[0].Cache != want {
			t.Errorf("%q: cache = %v, %v; want %v", body, got[0].Cache, err, want)
		}
	}
}

func TestResolveAppliesTheFilesLiteLLMCacheToTheServiceNamedOnTheCommandLine(t *testing.T) {
	got, err := Resolve([]string{"litellm"}, mustLoad(t, "services:\n  litellm:\n    cache: true\n"))
	if err != nil || !got[0].Cache {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestResolveRejectsCacheOnAnyServiceButLiteLLM(t *testing.T) {
	for _, svc := range []string{"redis", "ollama", "postgres"} {
		_, err := Resolve(nil, mustLoad(t, "services:\n  "+svc+":\n    cache: true\n"))
		if err == nil || !strings.Contains(err.Error(), svc+": cache is not supported (only litellm)") {
			t.Errorf("%s: err = %v", svc, err)
		}
	}
}

func TestResolveRejectsACacheThatIsNotABoolean(t *testing.T) {
	_, err := Resolve(nil, mustLoad(t, "services:\n  litellm:\n    cache: [redis]\n"))
	if err == nil || !strings.Contains(err.Error(), "litellm: cache must be true or false") {
		t.Errorf("err = %v", err)
	}
}

func TestLiteLLMConnectionSaysResponsesAreCachedInRedisOnlyWithCache(t *testing.T) {
	for _, on := range []bool{false, true} {
		got, _ := Resolve([]string{"litellm"}, nil)
		got[0].Cache = on
		var shown bool
		for _, d := range got[0].Connection() {
			shown = shown || d.Label == "Cache" && d.Template == "responses are cached in Redis"
		}
		if shown != on {
			t.Errorf("cache %v: line shown = %v", on, shown)
		}
	}
}

func TestMarshalWritesCacheTrueOnlyWhenOn(t *testing.T) {
	rs, _ := Resolve([]string{"litellm"}, nil)
	if b, _ := Marshal(rs); string(b) != "services:\n  litellm:\n" {
		t.Errorf("without cache: %q", b)
	}
	rs[0].Cache = true
	b, err := Marshal(rs)
	if err != nil || string(b) != "services:\n  litellm:\n    cache: true\n" {
		t.Fatalf("with cache: %q, %v", b, err)
	}
	again, err := Resolve(nil, mustLoad(t, string(b)))
	if err != nil || !again[0].Cache {
		t.Errorf("the written file resolves to cache %v, %v", again[0].Cache, err)
	}
}
