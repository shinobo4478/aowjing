package codefilms

// Phase 2: rebuild a film from its folder. The worker runs `sh build.sh` in
// codeFilmRoot + folder (the Lemo-Opuscar build: picture, mix, −14 LUFS master,
// subtitles, readcheck, poster) and, when it succeeds, reads the folder's files with
// the import's rules and stores them as a new version (source 'build').

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
	"github.com/shinobo4478/aowjing/backend/internal/pgconv"
)

const (
	// SettingShell is the sh that runs build.sh ("" = sh on PATH, else Git Bash's).
	SettingShell = "codeFilmShell"
	// BuildLimit is how long one build may run before it is stopped (owner's choice 2026-12-04).
	BuildLimit = 30 * time.Minute
	// buildStaleMinutes: a film still marked building after this long is taken as dead
	// (its worker stopped), so a new build may start.
	buildStaleMinutes = 35
	// maxLogBytes is how much of a build's output is kept (its END: the error is at the end).
	maxLogBytes   = 128 << 10
	logFlushEvery = 2 * time.Second
)

// FindShell picks the sh that runs build.sh: the setting when one is given (it must
// exist), else `sh` on PATH, else Git for Windows' sh.exe in its usual places. WSL's
// bash.exe is never taken: it would run build.sh in Linux, without the owner's node and ffmpeg.
func FindShell(setting string) (string, error) {
	if s := strings.TrimSpace(setting); s != "" {
		if st, err := os.Stat(s); err != nil || st.IsDir() {
			return "", fmt.Errorf("the shell %s set in Settings → Code films does not exist", s)
		}
		return s, nil
	}
	if p, err := exec.LookPath("sh"); err == nil {
		return p, nil
	}
	if runtime.GOOS == "windows" {
		var dirs []string
		for _, env := range []string{"ProgramW6432", "ProgramFiles", "ProgramFiles(x86)"} {
			if d := os.Getenv(env); d != "" {
				dirs = append(dirs, filepath.Join(d, "Git"))
			}
		}
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			dirs = append(dirs, filepath.Join(d, "Programs", "Git"))
		}
		for _, d := range dirs {
			p := filepath.Join(d, "bin", "sh.exe")
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
	}
	return "", errors.New("no sh was found: install Git for Windows, or set the shell in Settings → Code films")
}

// Builder runs build jobs (cmd/worker). Builds run one at a time: each renders with
// several processes and would only slow the others down.
type Builder struct {
	q     *sqlc.Queries
	store Store
	limit time.Duration
	// editLimit is how long one Claude run may take (a field so tests can shorten it).
	editLimit time.Duration
	mu        sync.Mutex
}

func NewBuilder(q *sqlc.Queries, store Store) *Builder {
	return &Builder{q: q, store: store, limit: BuildLimit, editLimit: EditLimit}
}

// FailInterrupted marks builds left "building" by a worker that stopped. Called when the worker starts.
func (b *Builder) FailInterrupted(ctx context.Context) (int64, error) {
	return b.q.FailInterruptedCodeFilmBuilds(ctx, "The worker stopped while this build was running: build again.")
}

// Run builds one film. It returns nil whatever the outcome (the outcome is stored on the
// film): a build is never retried by the queue.
func (b *Builder) Run(ctx context.Context, filmID string, voice bool) error {
	id, err := pgconv.ParseUUID(filmID)
	if err != nil {
		return nil
	}
	if _, err := b.q.GetCodeFilm(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return nil // deleted before it ran
	}
	_ = b.q.SetCodeFilmBuildLog(ctx, sqlc.SetCodeFilmBuildLogParams{ID: id, BuildLog: "Waiting for another film's build to finish…\n"})
	b.mu.Lock()
	defer b.mu.Unlock()

	// DB writes after the build use a context that a worker shutdown does not cancel.
	dbctx := context.WithoutCancel(ctx)
	if err := b.q.RunningCodeFilmBuild(ctx, sqlc.RunningCodeFilmBuildParams{ID: id, BuildLog: ""}); err != nil {
		b.finishFilm(dbctx, id, "failed", "", "Could not start: "+err.Error())
		return nil
	}
	_, logText, err := b.buildLocked(ctx, id, voice, "build")
	switch {
	case errors.Is(err, errFilmGone):
	case err != nil:
		b.finishFilm(dbctx, id, "failed", logText, err.Error())
	default:
		b.finishFilm(dbctx, id, "ready", logText, "")
	}
	return nil
}

// errFilmGone: the film was deleted while it was worked on (nothing is stored).
var errFilmGone = errors.New("the film was deleted")

// finishFilm records the outcome of the film's build (or edit) on the film.
func (b *Builder) finishFilm(ctx context.Context, id pgtype.UUID, status, logText, msg string) {
	if err := b.q.FinishCodeFilmBuild(ctx, sqlc.FinishCodeFilmBuildParams{ID: id, Status: status, BuildLog: logText, BuildError: msg}); err != nil {
		log.Printf("code film %s: record %s: %v", pgconv.UUIDString(id), status, err)
	}
	if msg != "" {
		log.Printf("code film %s: %s: %s", pgconv.UUIDString(id), status, msg)
	}
}

// buildLocked runs build.sh in the film's folder (b.mu held, the film marked building) and stores
// a success as a new version with the given source ('build', 'edit', 'revert'). It returns that
// version's id and the build's log; the error is a sentence for the owner (errFilmGone when the
// film was deleted meanwhile). The film's status is left to the caller.
func (b *Builder) buildLocked(ctx context.Context, id pgtype.UUID, voice bool, source string) (pgtype.UUID, string, error) {
	dbctx := context.WithoutCancel(ctx)
	film, err := b.q.GetCodeFilm(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, "", errFilmGone
	}
	if err != nil {
		return pgtype.UUID{}, "", errors.New("Could not load the film: " + err.Error())
	}
	dir, err := b.filmDir(ctx, film)
	if err != nil {
		return pgtype.UUID{}, "", err
	}
	if st, err := os.Stat(filepath.Join(dir, "build.sh")); err != nil || st.IsDir() {
		return pgtype.UUID{}, "", errors.New("The folder " + dir + " has no build.sh.")
	}
	shSetting, _ := b.q.GetSetting(ctx, SettingShell)
	shell, err := FindShell(shSetting)
	if err != nil {
		return pgtype.UUID{}, "", errors.New(capitalize(err.Error()) + ".")
	}

	out := newLogTail(maxLogBytes)
	fmt.Fprintf(out, "$ VOICE=%d %s build.sh   (in %s)\n", boolInt(voice), shell, dir)
	before := snapshot(dir, film.Folder, voice)

	// Push the log to the film while the build runs, so the page can show it.
	stopFlush := make(chan struct{})
	flushed := make(chan struct{})
	go func() {
		defer close(flushed)
		t := time.NewTicker(logFlushEvery)
		defer t.Stop()
		for {
			select {
			case <-stopFlush:
				return
			case <-t.C:
				if s, dirty := out.take(); dirty {
					_ = b.q.SetCodeFilmBuildLog(dbctx, sqlc.SetCodeFilmBuildLogParams{ID: id, BuildLog: s})
				}
			}
		}
	}()
	started := time.Now()
	runErr := runBuild(ctx, b.limit, shell, dir, voice, out)
	close(stopFlush)
	<-flushed
	fmt.Fprintf(out, "\n[%s]\n", time.Since(started).Round(time.Second))

	if runErr != nil {
		return pgtype.UUID{}, out.String(), runErr
	}

	facts := BuildFacts{LoudnessLufs: out.loudness, Readcheck: strings.Join(out.readcheck, "\n")}
	facts.FolderChanges = changedFiles(before, snapshot(dir, film.Folder, voice))
	facts.Log = out.String()

	files, closer, err := FilesFromDir(dir, film.Folder)
	if err != nil {
		return pgtype.UUID{}, facts.Log, errors.New("The build finished but its folder could not be read: " + err.Error())
	}
	defer closer.Close()
	// The film may have been deleted while it built: then nothing is stored.
	film, err = b.q.GetCodeFilm(dbctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, facts.Log, errFilmGone
	}
	if err != nil {
		return pgtype.UUID{}, facts.Log, errors.New("Could not reload the film: " + err.Error())
	}
	_, vid, err := saveVersion(dbctx, b.q, b.store, film.ProfileID, film.Folder, &film, files, source, facts)
	if err != nil {
		return pgtype.UUID{}, facts.Log, errors.New("The build finished but its film could not be kept: " + err.Error())
	}
	log.Printf("code film %s: %s done in %s", pgconv.UUIDString(id), source, time.Since(started).Round(time.Second))
	return vid, facts.Log, nil
}

// filmDir is codeFilmRoot + the film's folder, when it is on this machine.
func (b *Builder) filmDir(ctx context.Context, film sqlc.CodeFilm) (string, error) {
	root, _ := b.q.GetSetting(ctx, SettingRoot)
	if strings.TrimSpace(root) == "" {
		return "", errors.New("Set the film root folder in Settings → Code films first.")
	}
	dir := filepath.Join(strings.TrimSpace(root), film.Folder)
	if !isDir(dir) {
		return "", errors.New("The folder " + dir + " is not on the computer that runs the worker.")
	}
	return dir, nil
}

// runBuild runs build.sh and says why it failed (nil = exit code 0).
func runBuild(ctx context.Context, limit time.Duration, shell, dir string, voice bool, out *logTail) error {
	cctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(cctx, shell, "build.sh")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "VOICE="+strconv.Itoa(boolInt(voice)))
	cmd.Stdout, cmd.Stderr = out, out
	tree := newTree()
	defer tree.close()
	tree.prepare(cmd)
	// Stop the whole tree (node, ffmpeg, python started by build.sh), not only sh.
	cmd.Cancel = func() error { return tree.kill(cmd) }
	// A child that keeps the output pipe open must not hold Wait forever.
	cmd.WaitDelay = 15 * time.Second
	err := cmd.Start()
	if err == nil {
		tree.attach(cmd)
		err = cmd.Wait()
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(cctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("The build ran longer than %s and was stopped.", limitText(limit))
	case ctx.Err() != nil:
		return errors.New("The worker stopped while this build was running: build again.")
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return fmt.Errorf("build.sh stopped with exit code %d (the end of the log says why).", ee.ExitCode())
	}
	return fmt.Errorf("Could not run build.sh: %v.", err)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// --- the build's output ------------------------------------------------------

var (
	// mux.sh ends by printing the master's measured loudness: "    I:         -14.0 LUFS".
	loudnessLine = regexp.MustCompile(`^\s+I:\s+(-?\d+(?:\.\d+)?)\s+LUFS\s*$`)
)

// readcheckProblem: build.sh shows readcheck.mjs's lines without the "OK" ones; "BAD …" is
// text held too short to read (or never fully in frame), "readcheck: NOT CHECKED …" means it
// could not run. "--  … passing" lines are text marked as not meant to be read: no problem.
func readcheckProblem(line string) bool {
	return strings.HasPrefix(line, "BAD ") || strings.HasPrefix(line, "readcheck:")
}

// logTail keeps the end of a build's output (at most max bytes) and reads each line as it
// comes for the loudness and readcheck lines, so they are found even when the log is cut.
type logTail struct {
	mu        sync.Mutex
	max       int
	buf       []byte
	cut       bool
	dirty     bool
	partial   []byte
	loudness  *float64
	readcheck []string
}

func newLogTail(max int) *logTail { return &logTail{max: max} }

func (l *logTail) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = append(l.buf, p...)
	if len(l.buf) > l.max+l.max/4 {
		l.buf = append([]byte(nil), l.buf[len(l.buf)-l.max:]...)
		l.cut = true
	}
	l.dirty = true
	l.partial = append(l.partial, p...)
	for {
		i := bytes.IndexByte(l.partial, '\n')
		if i < 0 {
			break
		}
		l.line(string(l.partial[:i]))
		l.partial = l.partial[i+1:]
	}
	if len(l.partial) > 64<<10 { // a "line" this long is progress output, not a line worth reading
		l.partial = nil
	}
	return len(p), nil
}

func (l *logTail) line(s string) {
	s = strings.TrimRight(s, "\r")
	if i := strings.LastIndexByte(s, '\r'); i >= 0 { // progress redrawn with \r: the last state counts
		s = s[i+1:]
	}
	if m := loudnessLine.FindStringSubmatch(s); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			l.loudness = &v
		}
	}
	if readcheckProblem(s) && len(l.readcheck) < 200 {
		l.readcheck = append(l.readcheck, strings.TrimRight(s, " "))
	}
}

// String is the kept output as text: valid UTF-8, LF line ends, a note when its start was cut.
func (l *logTail) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text()
}

// take returns the text and whether it changed since the last take.
func (l *logTail) take() (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	d := l.dirty
	l.dirty = false
	return l.text(), d
}

func (l *logTail) text() string {
	b := l.buf
	prefix := ""
	if l.cut {
		// Start at a whole line (and so at a whole character).
		if i := bytes.IndexByte(b, '\n'); i >= 0 && i < len(b)-1 {
			b = b[i+1:]
		}
		prefix = "… (the start of the log was cut; its last " + strconv.Itoa(l.max/1024) + " KB are kept)\n"
	}
	s := strings.ToValidUTF8(string(b), "?")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	// The database rejects NUL in text.
	s = strings.ReplaceAll(s, "\x00", "")
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "?")
	}
	return prefix + s
}

// --- did the owner change the folder while it built? --------------------------

type fileStamp struct {
	size int64
	mod  time.Time
}

const maxSnapshotFiles = 20000

// isCoverPicture: the name (lower case) of the cover picture build.sh draws. cover.js is source.
func isCoverPicture(name string) bool {
	return name == "cover.jpg" || name == "cover.jpeg" || name == "cover.png"
}

// snapshot records the size and time of the folder's SOURCE files: everything except what
// build.sh writes (out/, stills/, the top-level .mp4, poster, cover picture and .srt files, and vo/ when
// the narration is voiced again) and caches (.git, node_modules, __pycache__).
func snapshot(dir, folder string, voice bool) map[string]fileStamp {
	m := map[string]fileStamp{}
	_ = walkSource(dir, voice, func(rel string, info fs.FileInfo) bool {
		if len(m) >= maxSnapshotFiles {
			return false
		}
		m[rel] = fileStamp{info.Size(), info.ModTime()}
		return true
	})
	return m
}

// walkSource calls fn with each SOURCE file of a film folder (slash path relative to dir):
// everything except what build.sh writes (out/, stills/, the top-level .mp4, poster and .srt
// files, and vo/ when skipVoice: the narration is voiced again) and caches (.git, node_modules,
// __pycache__). fn returns false to stop.
func walkSource(dir string, skipVoice bool, fn func(rel string, info fs.FileInfo) bool) error {
	stop := errors.New("stop")
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == dir {
				return err
			}
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		top := !strings.Contains(rel, "/")
		name := strings.ToLower(d.Name())
		if d.IsDir() {
			switch {
			case name == ".git" || name == "node_modules" || name == "__pycache__":
				return filepath.SkipDir
			case top && (name == "out" || name == "stills" || (skipVoice && name == "vo")):
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if top && (strings.HasSuffix(name, ".mp4") || strings.HasSuffix(name, ".srt") || strings.HasPrefix(name, "poster.") || isCoverPicture(name)) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if !fn(rel, info) {
			return stop
		}
		return nil
	})
	if errors.Is(err, stop) {
		return nil
	}
	return err
}

// changedFiles lists what differs between two snapshots ("" = nothing), at most 10 names.
func changedFiles(before, after map[string]fileStamp) string {
	var names []string
	for k, a := range after {
		if b, ok := before[k]; !ok || b.size != a.size || !b.mod.Equal(a.mod) {
			names = append(names, k)
		}
	}
	for k := range before {
		if _, ok := after[k]; !ok {
			names = append(names, k+" (removed)")
		}
	}
	sort.Strings(names)
	if len(names) > 10 {
		names = append(names[:10], fmt.Sprintf("… and %d more", len(names)-10))
	}
	return strings.Join(names, "\n")
}

func limitText(d time.Duration) string {
	if d >= time.Minute {
		return strconv.Itoa(int(d.Minutes())) + " minutes"
	}
	return d.String()
}
