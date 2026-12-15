//go:build integration

package api

import (
	"net/http"
	"testing"

	"github.com/staysup/agentbus/run"
)

func TestTurnArtifactReadsOnlyTheRecordedFile(t *testing.T) {
	e := stackEnv(t, stack{wire: func(agent, baseURL string, _ run.Access) (run.Launch, error) {
		return run.Launch{Path: "/bin/sh", Args: []string{"-c",
			`printf 'preview bytes' > 'example image.png'; printf 'other bytes' > other.txt; echo '{"type":"result","session_id":"artifact"}'`}}, nil
	}})
	turn := e.firstTurn(t, t.TempDir(), "claude", "make a preview", true)
	outcomeKept(t, e, turn.Turn)
	path := "/api/v0/turns/" + turn.Turn + "/artifact"
	if code, got := getRaw(e, token, path+"?path=example+image.png"); code != http.StatusOK || got != "preview bytes" {
		t.Fatalf("recorded preview: %d %q", code, got)
	}
	for _, tc := range []struct {
		token string
		query string
		want  int
	}{
		{"", "?path=example+image.png", http.StatusUnauthorized},
		{token, "?path=../example+image.png", http.StatusNotFound},
		{token, "?path=other.txt", http.StatusNotFound},
		{token, "?path=example+image.png&path=other.txt", http.StatusBadRequest},
	} {
		if code, _ := getRaw(e, tc.token, path+tc.query); code != tc.want {
			t.Errorf("%s: status %d, want %d", tc.query, code, tc.want)
		}
	}
}
