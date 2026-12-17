package run

import (
	"strings"
	"testing"

	"github.com/staysup/agentbus/event"
)

func TestFallbackPreservesAssignmentSender(t *testing.T) {
	for _, tt := range []struct {
		harness string
		label   string
	}{
		{"claude", "Claude Code"},
		{"codex", "Codex"},
		{"opencode", "OpenCode"},
	} {
		t.Run(tt.harness, func(t *testing.T) {
			engine, record := transcriptEngine(t, nil)
			for _, started := range []event.Event{
				{ID: "assigned", Kind: event.TurnStarted, Session: "s", Turn: "t_worker",
					Text: "Keep the public API unchanged.", Harness: tt.harness,
					Origin: &event.Origin{Kind: event.OriginAsked, Session: "s_coordinator", Turn: "t_coordinator"}},
				{ID: "person", Kind: event.TurnStarted, Session: "s", Turn: "t_person",
					Text: "Please run the tests too.", Harness: tt.harness},
			} {
				if _, _, err := record.Append(started); err != nil {
					t.Fatal(err)
				}
			}
			continuity, context, err := engine.asText("s", len("Continue."), transcriptLostHead, true)
			if err != nil || continuity != ByTranscript {
				t.Fatalf("expected fallback: continuity=%q err=%v", continuity, err)
			}
			for _, want := range []string{
				"--- Turn 1, an agent (session s_coordinator, turn t_coordinator) to " + tt.label + " ---\nKeep the public API unchanged.",
				"--- Turn 2, the person to " + tt.label + " ---\nPlease run the tests too.",
			} {
				if !strings.Contains(context, want) {
					t.Errorf("fallback is missing %q:\n%s", want, context)
				}
			}
		})
	}
}
