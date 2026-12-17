//go:build integration

package api

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/staysup/agentbus/run"
)

func TestTurnArtifactReadsOnlyTheRecordedFile(t *testing.T) {
	e := stackEnv(t, stack{wire: func(agent, baseURL string, _ run.Access) (run.Launch, error) {
		return run.Launch{Path: "/bin/sh", Args: []string{"-c", fmt.Sprintf(
			`printf 'preview bytes' > 'example image.png'; printf 'other bytes' > other.txt; dd if=/dev/zero of=oversized.png bs=1 count=0 seek=%d 2>/dev/null || exit 1; echo '{"type":"result","session_id":"artifact"}'`, maxArtifact+1)}}, nil
	}})
	turn := e.firstTurn(t, t.TempDir(), "claude", "make a preview", true)
	outcomeKept(t, e, turn.Turn)
	path := "/api/v0/turns/" + turn.Turn + "/artifact"
	response, got := do(t, e.req(t, http.MethodGet, path+"?path=example+image.png", nil))
	if response.StatusCode != http.StatusOK || got != "preview bytes" {
		t.Fatalf("recorded preview: %d %q", response.StatusCode, got)
	}
	for header, want := range map[string]string{
		"Content-Type": "application/octet-stream", "Content-Disposition": "attachment",
		"X-Content-Type-Options": "nosniff", "Cache-Control": "private, no-store",
	} {
		if got := response.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	for _, tc := range []struct {
		token string
		query string
		want  int
	}{
		{"", "?path=example+image.png", http.StatusUnauthorized},
		{token, "?path=../example+image.png", http.StatusNotFound},
		{token, "?path=other.txt", http.StatusNotFound},
		{token, "?path=oversized.png", http.StatusRequestEntityTooLarge},
		{token, "?path=example+image.png&path=other.txt", http.StatusBadRequest},
	} {
		if code, _ := getRaw(e, tc.token, path+tc.query); code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.query, code, tc.want)
		}
	}
}

func TestTurnArtifactKeepsTheVersionFromEachTurn(t *testing.T) {
	e := stackEnv(t, stack{wire: func(agent, baseURL string, _ run.Access) (run.Launch, error) {
		script := `for prompt; do :; done; printf '%s' "$prompt" > image.png; echo '{"type":"result","session_id":"artifact"}'`
		return run.Launch{Path: "/bin/sh", Args: []string{"-c", script, "sh"}}, nil
	}})
	first := e.firstTurn(t, t.TempDir(), "claude", "first bytes", true)
	outcomeKept(t, e, first.Turn)
	second := startTurn(t, e, fmt.Sprintf(`{"session":%q,"agent":"claude","prompt":"second bytes"}`, first.Session))
	outcomeKept(t, e, second.Turn)

	for _, tc := range []struct {
		turn string
		want string
	}{
		{first.Turn, "first bytes"},
		{second.Turn, "second bytes"},
	} {
		path := "/api/v0/turns/" + tc.turn + "/artifact?path=image.png"
		if code, got := getRaw(e, token, path); code != http.StatusOK || got != tc.want {
			t.Errorf("artifact from turn %s: %d %q, want %d %q", tc.turn, code, got, http.StatusOK, tc.want)
		}
	}
}
