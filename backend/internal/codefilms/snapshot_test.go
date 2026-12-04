package codefilms

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		return "<missing>"
	}
	return string(b)
}

func TestSnapshotRoundTrip(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "film.js", "one")
	write(t, dir, "vo/lines.json", "[1]")
	write(t, dir, "vo/a.wav", "WAV")
	write(t, dir, "out/video.mp4", "OUT")
	write(t, dir, "film.mp4", "MP4")
	write(t, dir, "subtitles_th.srt", "SRT")
	z, err := zipSource(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Claude changes one file, adds one, removes one; the build rewrites its outputs.
	write(t, dir, "film.js", "two")
	write(t, dir, "notes.md", "new")
	_ = os.Remove(filepath.Join(dir, "vo", "a.wav"))
	write(t, dir, "out/video.mp4", "OUT2")
	write(t, dir, "film.mp4", "MP4-2")
	if err := restoreSource(dir, z); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]string{
		"film.js": "one", "vo/a.wav": "WAV", "vo/lines.json": "[1]", "notes.md": "<missing>",
		"out/video.mp4": "OUT2", "film.mp4": "MP4-2", "subtitles_th.srt": "SRT",
	} {
		if got := read(t, dir, rel); got != want {
			t.Errorf("%s = %q, want %q", rel, got, want)
		}
	}
}

func TestRestoreRefusesBadNames(t *testing.T) {
	for _, name := range []string{"../evil.txt", "/abs.txt", "C:/x.txt", `a\b.txt`, "a/../../b"} {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte("x"))
		_ = zw.Close()
		dir := t.TempDir()
		if err := restoreSource(dir, buf.Bytes()); err == nil {
			t.Errorf("%q was accepted", name)
		}
	}
}

func TestRestoreLeavesUnchangedFilesAlone(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "film.js", "same")
	write(t, dir, "TREATMENT.md", "before")
	z, err := zipSource(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(dir, "film.js"), old, old); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "TREATMENT.md", "after")
	if err := restoreSource(dir, z); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "film.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Errorf("film.js was rewritten: time %v, want %v", info.ModTime(), old)
	}
	if got := read(t, dir, "TREATMENT.md"); got != "before" {
		t.Errorf("TREATMENT.md = %q, want before", got)
	}
}
