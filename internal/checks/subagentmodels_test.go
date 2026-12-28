package checks

import (
	"strings"
	"testing"
)

func TestSubagentModelsAllowsOnlyTheModelsOfTheProfile(t *testing.T) {
	tests := []struct {
		model string
		deny  bool
	}{
		{"grok-4.7", false},
		{"grok-4.5", false},
		{"composer-2.5", false},
		{"grok-4.7[effort=high]", false},
		{"grok-4.7[reasoning_effort=medium]", false},
		{"grok-4.7[reasoning_effort=medium,fast=false]", false},
		{"  Grok-4.7  ", false},
		{"inherit", false},
		{"claude-sonnet-5-5-high", true},
		{"gemini-3.1-pro", true},
		{"claude-opus-5[effort=high]", true},
		{"auto", true},
		// A prefix alone names no model, and a name that only contains one
		// of them is another provider's.
		{"grok-", true},
		{"composer-", true},
		{"my-grok-4.7", true},
		{"claude-grok-4.7", true},
		{"xai/grok-4.7", true},
		{"inherited", true},
		// Only a whole model name passes: nothing may follow it.
		{"grok-4.7\nclaude-opus-5", true},
		{"grok-4.7 claude-opus-5", true},
		{"grok-4.7\x00", true},
		{"grok-\u200b", true},
		{"grok-4.7[effort=high]claude", true},
		{"composer-2.5[effort=low]", false},
		{"InHeRiT", false},
		// The harness did not say which model runs: nothing proves it is one
		// of the profile.
		{"", true},
		{"   ", true},
	}
	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			v := SubagentModels(Action{Subagent: &Subagent{Type: "generalPurpose", Model: tt.model}}, DefaultSettings())
			if v.Deny != tt.deny {
				t.Fatalf("model %q: deny = %v, want %v (%+v)", tt.model, v.Deny, tt.deny, v)
			}
			if v.Deny && (v.UserMessage == "" || v.AgentMessage == "") {
				t.Errorf("model %q: a denial needs both messages, got %+v", tt.model, v)
			}
		})
	}
}

func TestSubagentModelsNamesTheSubagentAndTheModelItDenies(t *testing.T) {
	v := SubagentModels(Action{Subagent: &Subagent{Type: "computerUseV2", Model: "claude-sonnet-5-5-high"}}, DefaultSettings())
	for _, want := range []string{"computerUseV2", "claude-sonnet-5-5-high"} {
		if !strings.Contains(v.UserMessage, want) {
			t.Errorf("the message does not name %q: %s", want, v.UserMessage)
		}
	}
}

// An input that describes no subagent cannot be judged, and the check has
// nothing else to look at: it denies, whatever else the action carries.
func TestSubagentModelsDeniesAnActionThatIsNotASubagent(t *testing.T) {
	for name, action := range map[string]Action{
		"empty":   {},
		"command": {Command: "pnpm install"},
		"edit":    Edit("hello", "docs/notes.md"),
	} {
		if v := SubagentModels(action, DefaultSettings()); !v.Deny || !strings.Contains(v.AgentMessage, "subagent-models") {
			t.Errorf("%s: want a fail-closed denial naming the check, got %+v", name, v)
		}
	}
}

// The other checks judge files and commands; a subagent is not theirs to deny.
func TestOnlySubagentModelsJudgesASubagent(t *testing.T) {
	action := Action{Subagent: &Subagent{Type: "computerUseV2", Model: "claude-sonnet-5-5-high"}}
	for name, rule := range registry {
		if v := rule.Check(action, DefaultSettings()); v.Deny != (name == "subagent-models") {
			t.Errorf("%s: deny = %v for a subagent with a model outside the profile", name, v.Deny)
		}
	}
}
