//go:build integration

package main

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/staysup/agentbus/event"
)

func TestRecoveryDeliversRecordedAssignmentSender(t *testing.T) {
	home := t.TempDir()
	svc := runService(t, home, nil, 0)
	token := readToken(t, home)
	session, _ := startRunDirect(t, svc, token, "claude", claudeResultA)

	const assignment = "Keep the public API unchanged."
	appendBoth(t, svc, event.Event{
		ID: "evt_worker_assignment", Kind: event.TurnStarted, Time: time.Now(),
		Session: session, Turn: "t_worker_assignment", Harness: "claude",
		Continuity: "replay", ReplayFrom: "t_older", Text: assignment,
		Origin: &event.Origin{Kind: event.OriginAsked, Session: "s_coordinator", Turn: "t_coordinator"},
	})
	const correction = "Leave the billing module untouched."
	appendBoth(t, svc, event.Event{
		ID: "evt_worker_correction", Kind: event.ContextAdded, Time: time.Now(),
		Session: session, Turn: "t_worker_assignment", Exchange: "x_assignment",
		Added: []event.Added{{Kind: event.AddedNote, Note: 1, Message: "m_0000000000000001", Text: correction}},
	})

	report := filepath.Join(t.TempDir(), "received")
	t.Setenv("ABTEST_FAKE_OUT", report)
	code, response, raw := postMessage(t, svc, token, session, map[string]any{"prompt": "Continue."})
	if code != http.StatusAccepted {
		t.Fatalf("resume: %d %s", code, raw)
	}
	waitClosedN(t, svc, session, 2)
	turn := ranStarted(t, svc.store, response["turn"].(string))
	if turn.Continuity != "transcript" {
		t.Fatalf("continuity = %q, want transcript", turn.Continuity)
	}
	received := strings.Join(readReport(t, report).Args, "\n")
	if !strings.Contains(received, assignment) {
		t.Fatalf("the fake agent did not receive the recorded assignment: %q", received)
	}
	for _, line := range strings.Split(received, "\n") {
		if strings.Contains(line, ", the person to ") && strings.Contains(received, line+"\n"+assignment) {
			t.Fatalf("the fake agent was given a coordinator assignment attributed to the person:\n%s\n%s", line, assignment)
		}
	}
	if !strings.Contains(received, "t_coordinator") {
		t.Fatal("the fake agent did not receive the coordinator turn ID")
	}
	if !strings.Contains(received, correction) {
		t.Fatal("the fake agent did not receive the earlier delivered correction")
	}
}
