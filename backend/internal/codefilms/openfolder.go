package codefilms

import (
	"errors"
	"net/http"
	"os"
	"os/exec"
	"runtime"
)

// openFolder shows the film's source folder (codeFilmRoot + folder) in the file
// manager of the machine the api runs on. That is the owner's own computer while
// the app runs there; on a cloud server the folder does not exist and the answer
// is 404, so the screen hides the button (sourceDirExists).
func (h *Handler) openFolder(w http.ResponseWriter, r *http.Request) {
	film, ok := h.loadFilm(w, r)
	if !ok {
		return
	}
	d, err := h.filmDetail(r.Context(), film)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the film.")
		return
	}
	if d.SourceDir == "" {
		writeError(w, http.StatusUnprocessableEntity, "Set the film root folder in Settings → Code films first.")
		return
	}
	if !d.SourceDirExists {
		writeError(w, http.StatusNotFound, "The folder "+d.SourceDir+" is not on the computer that runs the app.")
		return
	}
	if err := h.openDir(d.SourceDir); err != nil {
		writeError(w, http.StatusInternalServerError, "Could not open the folder: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"opened": d.SourceDir})
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// openInFileManager starts Explorer / Finder / the desktop's file manager on dir
// and does not wait for it (explorer.exe even exits with 1 when it worked).
func openInFileManager(dir string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	case "linux":
		cmd = exec.Command("xdg-open", dir)
	default:
		return errors.New("no file manager known for " + runtime.GOOS)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	// Wait in the background so the finished process is reaped (a "goroutine": a light thread Go runs alongside).
	go func() { _ = cmd.Wait() }()
	return nil
}
