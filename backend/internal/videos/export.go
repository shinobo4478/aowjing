package videos

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
	"github.com/shinobo4478/aowjing/backend/internal/studio"
)

// clipFetchTimeout bounds downloading ONE clip from fal into the zip.
const clipFetchTimeout = 5 * time.Minute

// exportShot is what goes into the zip for one shot.
type exportShot struct {
	Position   int
	Seconds    int
	ClipURL    string // "" = no clip made yet
	Audio      []byte // nil = no voice-over
	AudioStale bool   // the narration changed after the audio was made
	// Talking: the take was made by a lip-sync model, so the clip itself carries the voice-over,
	// in sync with the mouth (the separate mp3 is only a copy).
	Talking   bool
	Narration string
}

// fetchFunc opens a clip for reading.
type fetchFunc func(ctx context.Context, rawURL string) (io.ReadCloser, error)

// httpFetch downloads a clip over http(s). The links come from our own generations
// table (what fal returned), never from the request.
func httpFetch(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("not an http(s) link")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("the link answered %s (fal keeps a file at least 7 days)", resp.Status)
	}
	return resp.Body, nil
}

// zipWriteError marks an error from writing the zip itself (the browser went away), as
// opposed to a clip that could not be read.
type zipWriteError struct{ err error }

func (e zipWriteError) Error() string { return e.err.Error() }
func (e zipWriteError) Unwrap() error { return e.err }

// writeExportZip writes the video for the editor as a zip: video/shot-NN.mp4 for each
// clip, audio/shot-NN.mp3 for each voice-over, and plan.txt (order, lengths, narration
// and anything that could not be downloaded). The media are already compressed, so they
// are STORED, which also keeps it fast; a clip is streamed through, not kept in memory
// or on disk. A clip that cannot be downloaded is noted in plan.txt and skipped, so the
// zip stays valid. A write error (the browser went away) is returned.
func writeExportZip(ctx context.Context, w io.Writer, title string, shots []exportShot, fetch fetchFunc) error {
	zw := zip.NewWriter(w)
	now := time.Now()
	notes := make(map[int][]string) // by shot position

	for _, s := range shots {
		if s.ClipURL != "" {
			if err := addClip(ctx, zw, fmt.Sprintf("video/shot-%02d.mp4", s.Position), s.ClipURL, now, fetch); err != nil {
				var werr zipWriteError
				if errors.As(err, &werr) {
					return werr.err
				}
				log.Printf("export: shot %d clip: %v", s.Position, err)
				notes[s.Position] = append(notes[s.Position], "the clip could not be downloaded: "+err.Error())
			}
		}
		if s.Audio != nil {
			if err := addEntry(zw, fmt.Sprintf("audio/shot-%02d.mp3", s.Position), zip.Store, s.Audio, now); err != nil {
				return err
			}
		}
	}

	if err := addEntry(zw, "plan.txt", zip.Deflate, []byte(planText(title, shots, notes)), now); err != nil {
		return err
	}
	return zw.Close()
}

func addClip(ctx context.Context, zw *zip.Writer, name, rawURL string, mod time.Time, fetch fetchFunc) error {
	cctx, cancel := context.WithTimeout(ctx, clipFetchTimeout)
	defer cancel()
	body, err := fetch(cctx, rawURL)
	if err != nil {
		return err
	}
	defer body.Close()
	// The entry is created only once the clip opened, so a failed download leaves
	// no empty file in the zip.
	fw, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: mod})
	if err != nil {
		return zipWriteError{err}
	}
	if _, err := io.Copy(fw, body); err != nil {
		// Half a clip is already in the zip; the request is not worth going on with.
		return zipWriteError{fmt.Errorf("writing %s: %w", name, err)}
	}
	return nil
}

func addEntry(zw *zip.Writer, name string, method uint16, data []byte, mod time.Time) error {
	fw, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: mod})
	if err != nil {
		return err
	}
	_, err = fw.Write(data)
	return err
}

// planText is plan.txt: the video as plain text, one block per shot, in order.
func planText(title string, shots []exportShot, notes map[int][]string) string {
	var made, seconds int
	for _, s := range shots {
		if s.ClipURL != "" {
			made++
			seconds += s.Seconds
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%d of %d shots made · %d s\n", title, made, len(shots), seconds)
	for _, s := range shots {
		fmt.Fprintf(&b, "\nShot %d · %d s\n", s.Position, s.Seconds)
		if s.ClipURL != "" {
			fmt.Fprintf(&b, "clip: video/shot-%02d.mp4\n", s.Position)
		} else {
			b.WriteString("clip: (not made yet)\n")
		}
		if s.Audio != nil {
			fmt.Fprintf(&b, "voice-over: audio/shot-%02d.mp3", s.Position)
			if s.AudioStale {
				b.WriteString(" (the narration has changed since it was made)")
			}
			b.WriteString("\n")
			if s.Talking {
				// A talking clip already has the voice-over in it, in sync with the mouth.
				b.WriteString("NOTE: this is a talking clip: its own sound IS the voice-over, in sync with the mouth. Use the clip's audio; do not lay the mp3 over it (it would sound doubled and drift).\n")
			}
		}
		if n := strings.TrimSpace(s.Narration); n != "" {
			fmt.Fprintf(&b, "narration: %s\n", n)
		}
		for _, n := range notes[s.Position] {
			fmt.Fprintf(&b, "NOTE: %s\n", n)
		}
	}
	return b.String()
}

// exportZip streams the whole video as one zip (see writeExportZip): the clip in use
// and the voice-over of every shot. Nothing is stored; clips are read from fal as they
// are written out. It spends nothing.
func (h *Handler) exportZip(w http.ResponseWriter, r *http.Request) {
	v, ok := h.loadVideo(w, r)
	if !ok {
		return
	}
	shots, err := h.q.ListShots(r.Context(), v.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the shots.")
		return
	}
	takes, err := h.takeByShot(r.Context(), v.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the clips.")
		return
	}
	audio, err := h.audioByShot(r.Context(), v.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to load the voice-overs.")
		return
	}

	// A clip with a stored copy is read from the disk first (fal links die after a week).
	stored := map[string]string{}
	var out []exportShot
	var anything bool
	for _, s := range shots {
		id := pgconv.UUIDString(s.ID)
		e := exportShot{Position: int(s.Position), Seconds: int(s.Seconds), Narration: s.NarrationTh}
		if t := takes[id]; t != nil && t.Output != "" {
			e.ClipURL, e.Seconds = t.Output, int(t.Seconds)
			e.Talking = studio.ValidLipsync(t.VideoModel)
			anything = true
		}
		if m := audio[id]; m != nil {
			a, err := h.q.GetShotAudioData(r.Context(), s.ID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				writeError(w, http.StatusInternalServerError, "Failed to load a voice-over.")
				return
			}
			if err == nil {
				e.Audio, e.AudioStale = a.Data, m.Text != s.NarrationTh
				anything = true
			}
		}
		out = append(out, e)
	}
	if !anything {
		writeError(w, http.StatusNotFound, "Nothing to download yet: no shot has a clip or a voice-over.")
		return
	}

	// An ASCII name for old browsers, and the real (maybe Thai) title for the rest.
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"video-export.zip\"; filename*=UTF-8''%s",
		url.PathEscape(fileSafe(v.Title)+".zip")))
	w.Header().Set("Cache-Control", "no-store")
	if err := writeExportZip(r.Context(), w, v.Title, out, func(ctx context.Context, u string) (io.ReadCloser, error) {
		if p := stored[u]; p != "" {
			if f, err := os.Open(p); err == nil {
				return f, nil
			}
		}
		return httpFetch(ctx, u)
	}); err != nil {
		// The headers are gone, so the browser just sees a short file; say why here.
		log.Printf("export: video %s: %v", pgconv.UUIDString(v.ID), err)
	}
}

// fileSafe makes a title usable as a file name.
func fileSafe(title string) string {
	var b strings.Builder
	for _, r := range title {
		switch r {
		case '\\', '/', ':', '*', '?', '"', '<', '>', '|', '\n', '\r', '\t':
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	s := strings.TrimSpace(b.String())
	if s == "" {
		return "video"
	}
	return s
}
