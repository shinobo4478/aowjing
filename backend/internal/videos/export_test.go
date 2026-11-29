package videos

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

// fakeClips serves clip bytes by link; a link not in the map fails like a
// deleted fal file would.
func fakeClips(clips map[string]string) fetchFunc {
	return func(_ context.Context, rawURL string) (io.ReadCloser, error) {
		body, ok := clips[rawURL]
		if !ok {
			return nil, errors.New("the link answered 404 Not Found")
		}
		return io.NopCloser(strings.NewReader(body)), nil
	}
}

func readZip(t *testing.T, b []byte) map[string]*zip.File {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("not a valid zip: %v", err)
	}
	out := map[string]*zip.File{}
	for _, f := range zr.File {
		out[f.Name] = f
	}
	return out
}

func content(t *testing.T, f *zip.File) string {
	t.Helper()
	rc, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, _ := io.ReadAll(rc)
	return string(b)
}

func TestWriteExportZipHasVideoAndAudioFoldersAndAPlan(t *testing.T) {
	shots := []exportShot{
		{Position: 1, Seconds: 6, ClipURL: "https://f/1.mp4", Audio: []byte("MP3-1"), Narration: "อยากผอมต้องอดข้าวจริงไหม"},
		{Position: 2, Seconds: 5, ClipURL: "https://f/2.mp4", Audio: []byte("MP3-2"), AudioStale: true},
		{Position: 3, Seconds: 4}, // not made yet
	}
	var buf bytes.Buffer
	err := writeExportZip(context.Background(), &buf, "My video", shots,
		fakeClips(map[string]string{"https://f/1.mp4": "CLIP-1", "https://f/2.mp4": "CLIP-2"}))
	if err != nil {
		t.Fatal(err)
	}
	files := readZip(t, buf.Bytes())

	for name, want := range map[string]string{
		"video/shot-01.mp4": "CLIP-1", "video/shot-02.mp4": "CLIP-2",
		"audio/shot-01.mp3": "MP3-1", "audio/shot-02.mp3": "MP3-2",
	} {
		f := files[name]
		if f == nil {
			t.Fatalf("%s is missing; got %v", name, keys(files))
		}
		if got := content(t, f); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
		// Media are already compressed: stored, not deflated again.
		if f.Method != zip.Store {
			t.Errorf("%s method = %d, want Store", name, f.Method)
		}
	}
	if _, ok := files["video/shot-03.mp4"]; ok {
		t.Error("a shot with no clip must have no video file")
	}

	plan := content(t, files["plan.txt"])
	for _, want := range []string{
		"My video", "2 of 3 shots made · 11 s",
		"clip: video/shot-01.mp4", "voice-over: audio/shot-01.mp3", "narration: อยากผอมต้องอดข้าวจริงไหม",
		"voice-over: audio/shot-02.mp3 (the narration has changed since it was made)",
		"clip: (not made yet)",
	} {
		if !strings.Contains(plan, want) {
			t.Errorf("plan.txt lacks %q:\n%s", want, plan)
		}
	}
}

func TestWriteExportZipSkipsAClipThatCannotBeDownloaded(t *testing.T) {
	shots := []exportShot{
		{Position: 1, Seconds: 6, ClipURL: "https://f/gone.mp4", Audio: []byte("MP3-1")},
		{Position: 2, Seconds: 6, ClipURL: "https://f/2.mp4"},
	}
	var buf bytes.Buffer
	if err := writeExportZip(context.Background(), &buf, "t", shots, fakeClips(map[string]string{"https://f/2.mp4": "CLIP-2"})); err != nil {
		t.Fatalf("a deleted clip must not fail the whole zip: %v", err)
	}
	files := readZip(t, buf.Bytes())
	if _, ok := files["video/shot-01.mp4"]; ok {
		t.Error("a clip that failed must leave no (empty) file behind")
	}
	if files["video/shot-02.mp4"] == nil || files["audio/shot-01.mp3"] == nil {
		t.Errorf("the other files must still be there: %v", keys(files))
	}
	if plan := content(t, files["plan.txt"]); !strings.Contains(plan, "NOTE: the clip could not be downloaded: the link answered 404") {
		t.Errorf("the plan must say what failed:\n%s", plan)
	}
}

func TestWriteExportZipReturnsAWriteError(t *testing.T) {
	// The browser went away: stop instead of reading every remaining clip.
	err := writeExportZip(context.Background(), failingWriter{}, "t",
		[]exportShot{{Position: 1, Seconds: 6, ClipURL: "https://f/1.mp4"}},
		fakeClips(map[string]string{"https://f/1.mp4": strings.Repeat("x", 1<<20)}))
	if err == nil {
		t.Error("a failing writer must be reported")
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestFileSafe(t *testing.T) {
	for in, want := range map[string]string{
		"ลดน้ำหนัก": "ลดน้ำหนัก", `a/b:c*d?"e`: "a b c d  e", "  ": "video", "": "video",
	} {
		if got := fileSafe(in); got != want {
			t.Errorf("fileSafe(%q) = %q, want %q", in, got, want)
		}
	}
}

func keys(m map[string]*zip.File) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestPlanSaysATalkingClipCarriesItsOwnVoice(t *testing.T) {
	shots := []exportShot{
		{Position: 1, Seconds: 5, ClipURL: "https://f/1.mp4", Audio: []byte("MP3-1")},
		{Position: 2, Seconds: 6, ClipURL: "https://f/2.mp4", Audio: []byte("MP3-2"), Talking: true},
	}
	var buf bytes.Buffer
	if err := writeExportZip(context.Background(), &buf, "v", shots,
		fakeClips(map[string]string{"https://f/1.mp4": "C1", "https://f/2.mp4": "C2"})); err != nil {
		t.Fatal(err)
	}
	plan := content(t, readZip(t, buf.Bytes())["plan.txt"])
	if n := strings.Count(plan, "this is a talking clip"); n != 1 {
		t.Errorf("the note must appear once, for shot 2 only; got %d:\n%s", n, plan)
	}
	if !strings.Contains(plan, "do not lay the mp3 over it") {
		t.Errorf("the note must say what to do:\n%s", plan)
	}
}
