package cli

import (
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/stack"
)

// cacheKeys checks litellm (one down from redis), then moves to its cache row
// (litellm, no database, postgres, cache) and ticks it.
var cacheKeys = []string{arrowDown, " ", arrowDown, arrowDown, arrowDown, " ", "\r"}

func TestCheckingLiteLLMShowsAnUntickedCacheRowUnderItsDatabaseRows(t *testing.T) {
	var out strings.Builder
	runChecklist(&keyReader{keys: []string{arrowDown, " ", "\r"}}, &out, checklistOf("redis", "litellm"), 80, nil)
	frame := lastFrame(out.String())
	for _, want := range []string{"(x) no database", "( ) use the PostgreSQL database", "[ ] cache responses in Redis"} {
		if !strings.Contains(frame, want) {
			t.Errorf("frame lacks %q: %q", want, frame)
		}
	}
	if strings.Index(frame, "cache responses in Redis") < strings.Index(frame, "use the PostgreSQL database") {
		t.Errorf("the cache row is not below the database rows: %q", frame)
	}
}

func TestTickingTheCacheRowChecksRedis(t *testing.T) {
	names, subs, _ := runChecklist(&keyReader{keys: cacheKeys}, io.Discard, checklistOf("redis", "litellm"), 80, nil)
	if !reflect.DeepEqual(names, []string{"redis", "litellm"}) || !reflect.DeepEqual(subs["cache"], []string{"litellm"}) {
		t.Errorf("names = %v, subs = %v", names, subs)
	}
}

func TestTickingTheCacheRowLeavesTheCursorOnTheRowAndTicksOnlyIt(t *testing.T) {
	// Redis's row appears above, so a second space on the same row unticks the cache and keeps redis.
	keys := append(append([]string{}, cacheKeys[:len(cacheKeys)-1]...), " ", "\r")
	names, subs, _ := runChecklist(&keyReader{keys: keys}, io.Discard, checklistOf("redis", "litellm"), 80, nil)
	if !reflect.DeepEqual(names, []string{"redis", "litellm"}) || len(subs["cache"]) != 0 {
		t.Errorf("names = %v, subs = %v; want the cache unticked and redis still checked", names, subs)
	}
}

func TestTickingTheCacheRowDoesNotCheckRedisThatIsRunning(t *testing.T) {
	names, subs, _ := runChecklist(&keyReader{keys: cacheKeys}, io.Discard, checklistOf("redis", "litellm"), 80, map[string]bool{"redis": true})
	if !reflect.DeepEqual(names, []string{"litellm"}) || !reflect.DeepEqual(subs["cache"], []string{"litellm"}) {
		t.Errorf("names = %v, subs = %v", names, subs)
	}
}

func TestTickingTheCacheRowKeepsRedisCheckedWhenItWasAlready(t *testing.T) {
	keys := append([]string{" "}, cacheKeys...) // redis first
	names, _, _ := runChecklist(&keyReader{keys: keys}, io.Discard, checklistOf("redis", "litellm"), 80, nil)
	if !reflect.DeepEqual(names, []string{"redis", "litellm"}) {
		t.Errorf("names = %v, want redis still checked", names)
	}
}

func TestUncheckingLiteLLMHidesTheCacheRowAndClearsItsTick(t *testing.T) {
	var out strings.Builder
	// check litellm, tick cache, go up to litellm and uncheck it.
	keys := []string{arrowDown, " ", arrowDown, arrowDown, arrowDown, " ", arrowUp, arrowUp, arrowUp, " ", "\r"}
	_, subs, _ := runChecklist(&keyReader{keys: keys}, &out, checklistOf("redis", "litellm"), 80, map[string]bool{"redis": true})
	if frame := lastFrame(out.String()); strings.Contains(frame, "cache") || len(subs) != 0 {
		t.Errorf("frame = %q, subs = %v", frame, subs)
	}
}

func TestOnlyLiteLLMHasACacheRow(t *testing.T) {
	for _, s := range checklistOf("redis", "litellm", "ollama", "postgres") {
		has := false
		for _, o := range subOptions(s) {
			has = has || o.key == "cache"
		}
		if has != (s.Name == "litellm") {
			t.Errorf("%s: cache row = %v", s.Name, has)
		}
	}
}

func TestUpFromTheChecklistWithTheCacheTickedStartsLiteLLMCachingAndPrintsIt(t *testing.T) {
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		return []string{"redis", "litellm"}, map[string][]string{"database:none": {"litellm"}, "cache": {"litellm"}}, nil
	}
	code, out, errOut := run("up")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if strings.Join(call.names, ",") != "redis,litellm" || !call.specs[1].Cache {
		t.Errorf("started %v, cache %v", call.names, call.specs[1].Cache)
	}
	if !strings.Contains(out, "Cache: responses are cached in Redis\n") {
		t.Errorf("up output lacks the cache line:\n%s", out)
	}
}

func TestUpFromTheChecklistWithoutTheCacheTickedDoesNotCache(t *testing.T) {
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		return []string{"litellm"}, map[string][]string{"database:none": {"litellm"}}, nil
	}
	_, out, _ := run("up")
	if call.specs[0].Cache || strings.Contains(out, "Cache:") {
		t.Errorf("cache %v; output:\n%s", call.specs[0].Cache, out)
	}
}

func TestUpPrintsTheCacheLineWhenTheFileTurnsTheCacheOn(t *testing.T) {
	inProject(t, "services:\n  redis:\n  litellm:\n    cache: true\n")
	_, out, _ := run("up")
	if !strings.Contains(out, "Cache: responses are cached in Redis\n") {
		t.Errorf("output:\n%s", out)
	}
	inProject(t, "services:\n  redis:\n  litellm:\n")
	if _, out, _ := run("up"); strings.Contains(out, "Cache:") {
		t.Errorf("output without cache:\n%s", out)
	}
}

func TestStatusShowsTheCacheLineOfALiteLLMStartedWithTheCache(t *testing.T) {
	inProjectWithContainers(t, healthy("litellm"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{"litellm": {Version: "v1.113.4", Cache: true}})
	if _, out, _ := run("status"); !strings.Contains(out, "Cache: responses are cached in Redis") {
		t.Errorf("status = %q", out)
	}
}

func TestStatusFollowsWhatLiteLLMWasStartedWithNotTheFile(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t, healthy("litellm"), healthy("redis")), "services:\n  litellm:\n    cache: true\n")
	withRecorded(t, map[string]stack.Settings{"litellm": {Version: "v1.113.4"}})
	if _, out, _ := run("status"); strings.Contains(out, "Cache:") {
		t.Errorf("status = %q, want no cache line: litellm runs without the cache", out)
	}
}

func TestConfigCreateWritesCacheTrueForALiteLLMRunningWithIt(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("litellm"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{"litellm": {Version: "v1.113.4", Cache: true}})
	if code, _, errOut := run("config", "create"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got, want := readConfig(t, dir), "services:\n  redis:\n  litellm:\n    cache: true\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateWritesNoCacheForALiteLLMRunningWithoutItWhateverTheOldFileSays(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("litellm"))
	writeConfig(t, dir, "services:\n  litellm:\n    cache: true\n")
	withRecorded(t, map[string]stack.Settings{"litellm": {Version: "v1.113.4"}})
	if code, _, _ := run("config", "create", "--force"); code != 0 {
		t.Fatal(code)
	}
	if got, want := readConfig(t, dir), "services:\n  litellm:\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}
