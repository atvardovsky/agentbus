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
	for _, line := range strings.Split(received, "\n") {
		if strings.Contains(line, ", an agent (session s_coordinator, turn t_coordinator) to ") &&
			strings.Contains(received, line+"\n"+assignment) {
			return
		}
	}
	t.Fatalf("the fake agent did not receive the assignment with its coordinator heading:\n%s", received)
}
