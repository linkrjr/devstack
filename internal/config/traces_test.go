package config

import "testing"

func TestLiteLLMConnectionSaysTracesGoToLGTMOnlyWhenTheyDo(t *testing.T) {
	for _, on := range []bool{false, true} {
		got, _ := Resolve([]string{"litellm"}, nil)
		got[0].Traces = on
		var shown bool
		for _, d := range got[0].Connection() {
			shown = shown || d.Label == "Traces" && d.Template == "sent to lgtm"
		}
		if shown != on {
			t.Errorf("traces %v: line shown = %v", on, shown)
		}
	}
}

func TestTracesAreNotAConfigKeyAndNeverWrittenByMarshal(t *testing.T) {
	rs, _ := Resolve([]string{"litellm"}, nil)
	rs[0].Traces = true
	if b, _ := Marshal(rs); string(b) != "services:\n  litellm:\n" {
		t.Errorf("Marshal = %q: lgtm in the stack turns the traces on by itself", b)
	}
	if _, err := Load(writeConfig(t, "services:\n  litellm:\n    traces: true\n")); err == nil {
		t.Error("a traces key was accepted")
	}
}
