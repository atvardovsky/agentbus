package run

import (
	"strings"
	"testing"

	"github.com/staysup/agentbus/event"
)

func TestFallbackPreservesAssignmentSender(t *testing.T) {
	engine, record := transcriptEngine(t, nil)
	_, _, err := record.Append(event.Event{
		ID: "assigned", Kind: event.TurnStarted, Session: "s", Turn: "t_worker",
		Text: "Keep the public API unchanged.", Harness: "claude",
		Origin: &event.Origin{Kind: event.OriginAsked, Session: "s_coordinator", Turn: "t_coordinator"},
	})
	if err != nil {
		t.Fatal(err)
	}
	continuity, context, err := engine.asText("s", len("Continue."), transcriptLostHead, true)
	if err != nil || continuity != ByTranscript || !strings.Contains(context, "Keep the public API unchanged.") {
		t.Fatalf("expected fallback with the saved assignment: continuity=%q text=%q err=%v", continuity, context, err)
	}
	if strings.Contains(context, "--- Turn 1, the person to ") || !strings.Contains(context, "t_coordinator") {
		t.Fatalf("fallback mislabeled the coordinator's assignment and omitted its recorded sender:\n%s", context)
	}
}
