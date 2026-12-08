package codefilms

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The lines are what mars-water's build printed (out/build.log), plus readcheck lines as
// build.sh shows them (the OK lines are filtered out by build.sh itself).
func TestLogTailFindsLoudnessAndReadcheck(t *testing.T) {
	l := newLogTail(1 << 20)
	for _, chunk := range []string{
		"w0 420/480  20s\r\nw1 4", "20/480  20s\n",
		"/h/Workspace/opuscar-project/mars-water/mars-water.mp4\n",
		"    I:         -14.0 LUFS\n    LRA:         3.7 LU\n    Peak:       -1.5 dBFS\n",
		"BAD NEXT STOP          at 9.20s    8 chars  need 2.03s  got 0.44s  \"NEXT STOP\"\n",
		"--  credits            at 58.00s  passing (pass: true), not timed  \"x\"\n",
		"readcheck: NOT CHECKED — window.DUR is not a positive number. This is not a pass.\n",
		"done: /h/x.mp4\n",
	} {
		_, _ = l.Write([]byte(chunk))
	}
	if l.loudness == nil || *l.loudness != -14.0 {
		t.Fatalf("loudness: %v", l.loudness)
	}
	if len(l.readcheck) != 2 || !strings.HasPrefix(l.readcheck[0], "BAD NEXT STOP") || !strings.HasPrefix(l.readcheck[1], "readcheck: NOT CHECKED") {
		t.Fatalf("readcheck: %q", l.readcheck)
	}
	if s := l.String(); strings.Contains(s, "\r") || !strings.HasSuffix(s, "done: /h/x.mp4\n") {
		t.Fatalf("log: %q", s)
	}
	if _, dirty := l.take(); !dirty {
		t.Fatal("a new log should be dirty")
	}
	if _, dirty := l.take(); dirty {
		t.Fatal("taken twice without a write should not be dirty")
	}
}

func TestLogTailKeepsTheEnd(t *testing.T) {
	l := newLogTail(1000)
	for i := 0; i < 200; i++ {
		_, _ = io.WriteString(l, "line ดาวอังคาร "+strings.Repeat("x", 20)+"\n")
	}
	_, _ = io.WriteString(l, "the last line\n")
	s := l.String()
	if !strings.HasPrefix(s, "… (the start of the log was cut") || !strings.HasSuffix(s, "the last line\n") || len(s) > 1300 {
		t.Fatalf("cut log (%d bytes): %q", len(s), s[:80])
	}
	// The kept part starts on a whole line.
	if body := s[strings.IndexByte(s, '\n')+1:]; !strings.HasPrefix(body, "line ") {
		t.Fatalf("first kept line: %q", body[:30])
	}
}

func TestSnapshotSeesOnlySourceFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, s string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"build.sh", "film.js", "vo/lines.json", "out/video.mp4", "stills/a.jpg", "mars-water.mp4", "poster.jpg", "subtitles_th.srt"} {
		write(f, "a")
	}
	before := snapshot(dir, "mars-water", false)
	if _, ok := before["film.js"]; !ok || len(before) != 3 {
		t.Fatalf("snapshot: %v", before)
	}
	// What the build writes is not a change; the owner's edit of film.js is.
	write("out/video.mp4", "bb")
	write("mars-water.mp4", "bb")
	write("poster.jpg", "bb")
	if c := changedFiles(before, snapshot(dir, "mars-water", false)); c != "" {
		t.Fatalf("build outputs counted as changes: %q", c)
	}
	write("film.js", "edited")
	_ = os.Remove(filepath.Join(dir, "build.sh"))
	if c := changedFiles(before, snapshot(dir, "mars-water", false)); c != "build.sh (removed)\nfilm.js" {
		t.Fatalf("changes: %q", c)
	}
	// With VOICE=1 the build rewrites vo/.
	if _, ok := snapshot(dir, "mars-water", true)["vo/lines.json"]; ok {
		t.Fatal("vo/ should be left out when the narration is voiced again")
	}
}

func TestFilesFromDirUsesTheImportRules(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"Mars-Water.MP4": "film", "bigger.mp4": strings.Repeat("x", 100), "out/video.mp4": "picture only",
		"POSTER.jpg": string(jpegBytes), "a.srt": "1", "subtitles_th.srt": "2", "TREATMENT.md": "# T — Treatment\n",
		"facts.md": "f", "CREDITS": "c", "Cover.JPG": string(jpegBytes), "cover.js": "source, not a picture",
	}
	for name, s := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(s), 0o644)
	}
	in, closer, err := FilesFromDir(dir, "mars-water")
	if err != nil {
		t.Fatal(err)
	}
	defer closer.Close()
	if in.VideoName != "Mars-Water.MP4" || in.SrtName != "subtitles_th.srt" || in.PosterName != "POSTER.jpg" || in.CoverName != "Cover.JPG" || len(in.Cover) != len(jpegBytes) ||
		in.TreatmentName != "TREATMENT.md" || in.FactsName != "facts.md" || in.CreditsName != "CREDITS" || string(in.Credits) != "c" {
		t.Fatalf("picked: %+v", in)
	}
	// No <folder>.mp4: the largest top-level one; never out/video.mp4.
	_ = closer.Close()
	_ = os.Remove(filepath.Join(dir, "Mars-Water.MP4"))
	in, closer, _ = FilesFromDir(dir, "mars-water")
	if in.VideoName != "bigger.mp4" {
		t.Fatalf("fallback video: %q", in.VideoName)
	}
	_ = closer.Close()
}

func TestFindShell(t *testing.T) {
	if _, err := FindShell(filepath.Join(t.TempDir(), "nope.exe")); err == nil {
		t.Fatal("a missing shell in the setting should be refused")
	}
	f := filepath.Join(t.TempDir(), "sh.exe")
	_ = os.WriteFile(f, nil, 0o755)
	if got, err := FindShell(" " + f + " "); err != nil || got != f {
		t.Fatalf("setting: %q %v", got, err)
	}
}

func TestChangedFilesCapsTheList(t *testing.T) {
	after := map[string]fileStamp{}
	for i := 0; i < 13; i++ {
		after[string(rune('a'+i))] = fileStamp{1, time.Unix(0, 0)}
	}
	c := changedFiles(map[string]fileStamp{}, after)
	if !strings.HasSuffix(c, "… and 3 more") || strings.Count(c, "\n") != 10 {
		t.Fatalf("%q", c)
	}
}
