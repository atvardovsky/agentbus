package run

import (
	"strings"
	"testing"

	"github.com/staysup/agentbus/event"
)

func TestFallbackPreservesDeliveredNote(t *testing.T) {
	engine, record := transcriptEngine(t, nil)
	turnWith(t, record, 1, "", "claude", "claude-haiku", "Review the whole change.", "I reviewed the first file.")
	const correction = "Leave internal/billing untouched."
	_, _, err := record.Append(event.Event{
		ID: "note1", Kind: event.ContextAdded, Session: "s", Turn: "t1", Exchange: "x-t1",
		Added: []event.Added{{
			Kind: event.AddedNote, Note: 1, Text: event.NoteMark + " with a message from the person.\n\n" + correction,
			Message: "m_0000000000000001", From: &event.By{Kind: event.ByPerson},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := record.TurnNotes("s", "t1")
	if err != nil || len(stored) != 1 || !strings.Contains(stored[0].Text, correction) {
		t.Fatalf("probe did not store the delivered note: %+v, %v", stored, err)
	}
	continuity, context, err := engine.asText("s", len("Continue."), transcriptLostHead, true)
	if err != nil || continuity != ByTranscript || !strings.Contains(context, "I reviewed the first file.") {
		t.Fatalf("did not get the fallback transcript: continuity=%q context=%q err=%v", continuity, context, err)
	}
	if !strings.Contains(context, correction) {
		t.Fatalf("record contains delivered correction %q, but fallback prompt omits it:\n%s", correction, context)
	}
}
