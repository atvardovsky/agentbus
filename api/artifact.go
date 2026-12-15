package api

import (
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
)

const maxArtifact = 24 << 20

// turnArtifact only opens a blob named by an authorized turn's recorded
// changes. A browser supplies a path to match in that record, never a hash or
// a path for the service to open on disk.
func (a *API) turnArtifact(w http.ResponseWriter, r *http.Request, id string) {
	t, ok := a.turnByID(w, r, id)
	if !ok {
		return
	}
	paths := r.URL.Query()["path"]
	if len(paths) != 1 || paths[0] == "" {
		writeError(w, http.StatusBadRequest, "Give one recorded artifact path.")
		return
	}
	changes, err := a.turnRecordChanges(t)
	if err != nil {
		a.internal(w)
		return
	}
	if a.cfg.Artifacts != nil && changes != nil && artifactExtension(paths[0]) {
		for _, file := range changes.Files {
			if file.Path != paths[0] || (file.Change != "added" && file.Change != "modified") || file.SHA256 == "" || file.Size < 0 {
				continue
			}
			if file.Size > maxArtifact {
				writeError(w, http.StatusRequestEntityTooLarge, "The recorded artifact is too large to preview.")
				return
			}
			blob, err := a.cfg.Artifacts.Open(r.Context(), file.SHA256)
			if err != nil {
				break
			}
			defer blob.Close()
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Content-Disposition", "attachment")
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("Content-Length", strconv.FormatInt(file.Size, 10))
			w.WriteHeader(http.StatusOK)
			_, _ = io.CopyN(w, blob, file.Size)
			return
		}
	}
	writeError(w, http.StatusNotFound, "No such recorded artifact.")
}

func artifactExtension(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".drawio", ".png", ".jpeg", ".jpg", ".gif", ".webp", ".avif",
		".mp3", ".ogg", ".wav", ".m4a", ".mp4", ".webm":
		return true
	default:
		return false
	}
}
