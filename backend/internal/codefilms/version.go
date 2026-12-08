package codefilms

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/shinobo4478/aowjing/backend/internal/clipstore"
	"github.com/shinobo4478/aowjing/backend/internal/database/sqlc"
)

// FilmFiles are the files of one film folder, read either from a browser upload
// (importFilm) or from the folder itself after a build (Builder). Both go through
// saveVersion, so the two paths keep exactly the same rules.
type FilmFiles struct {
	VideoName string
	Video     io.Reader
	// Each optional file: its name (for messages) and up to its limit + 1 bytes (nil = absent).
	PosterName, CoverName, SrtName, TreatmentName, FactsName, CreditsName string
	Poster, Cover, Srt, Treatment, Facts, Credits                         []byte
}

// BuildFacts is what a build adds to its version (all empty for an import).
type BuildFacts struct {
	Log           string
	LoudnessLufs  *float64
	Readcheck     string
	FolderChanges string
}

// fieldError is a problem with one of the film's files: the import answers it as a 422
// on that field, the build stores it as the reason it failed.
type fieldError struct{ Field, Msg string }

func (e *fieldError) Error() string { return e.Msg }

// saveVersion checks the files, stores the film's mp4 and adds a version. film is the film
// to add to (a build), or nil to find the film by its folder or create it (an import).
func saveVersion(ctx context.Context, q *sqlc.Queries, store Store, profileID pgtype.UUID, folder string,
	film *sqlc.CodeFilm, in FilmFiles, source string, b BuildFacts) (sqlc.CodeFilm, pgtype.UUID, error) {
	if in.Video == nil {
		return sqlc.CodeFilm{}, pgtype.UUID{}, &fieldError{"video", "The folder has no finished .mp4 film."}
	}
	texts := map[string]string{}
	for _, t := range []struct {
		field, name string
		b           []byte
	}{{"treatment", in.TreatmentName, in.Treatment}, {"facts", in.FactsName, in.Facts}, {"credits", in.CreditsName, in.Credits}} {
		s, problem := cleanText(t.name, t.b, maxTextBytes)
		if problem != "" {
			return sqlc.CodeFilm{}, pgtype.UUID{}, &fieldError{t.field, problem}
		}
		texts[t.field] = s
	}
	srt, problem := cleanText(in.SrtName, in.Srt, maxSrtBytes)
	if problem != "" {
		return sqlc.CodeFilm{}, pgtype.UUID{}, &fieldError{"srt", problem}
	}
	srtName := ""
	if in.Srt != nil {
		srtName = filepath.Base(in.SrtName)
	}
	poster, posterType, problem := checkPicture("poster", in.Poster)
	if problem != "" {
		return sqlc.CodeFilm{}, pgtype.UUID{}, &fieldError{"poster", problem}
	}
	cover, coverType, problem := checkPicture("cover", in.Cover)
	if problem != "" {
		return sqlc.CodeFilm{}, pgtype.UUID{}, &fieldError{"cover", problem}
	}

	// Store the film, then read its header from the stored file.
	path, err := store.Put(ctx, "film-"+randomName(), in.Video)
	if err != nil {
		if errors.Is(err, clipstore.ErrTooLarge) {
			return sqlc.CodeFilm{}, pgtype.UUID{}, &fieldError{"video", "The film is larger than 300 MB."}
		}
		log.Printf("code film: store %s: %v", folder, err)
		return sqlc.CodeFilm{}, pgtype.UUID{}, errors.New("could not store the film file")
	}
	keep := false
	defer func() {
		if !keep {
			_ = store.Delete(path)
		}
	}()
	f, err := store.Open(path)
	if err != nil {
		return sqlc.CodeFilm{}, pgtype.UUID{}, errors.New("could not read the stored film")
	}
	st, _ := f.Stat()
	info, err := ReadMP4(f, st.Size())
	_ = f.Close()
	if err != nil {
		return sqlc.CodeFilm{}, pgtype.UUID{}, &fieldError{"video", "That file is not an MP4 film this app can read."}
	}

	var target sqlc.CodeFilm
	if film != nil {
		target = *film
	} else {
		target, err = q.GetCodeFilmByFolder(ctx, sqlc.GetCodeFilmByFolderParams{ProfileID: profileID, Folder: folder})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			title := TitleFrom(texts["treatment"])
			if title == "" {
				title = folder
			}
			target, err = q.CreateCodeFilm(ctx, sqlc.CreateCodeFilmParams{ProfileID: profileID, Folder: folder, Title: truncateRunes(title, maxTitleLen)})
			if err != nil {
				return sqlc.CodeFilm{}, pgtype.UUID{}, errors.New("failed to save the film")
			}
		case err != nil:
			return sqlc.CodeFilm{}, pgtype.UUID{}, errors.New("failed to look up the film")
		}
	}
	number, err := q.NextCodeFilmVersionNumber(ctx, target.ID)
	if err != nil {
		return sqlc.CodeFilm{}, pgtype.UUID{}, errors.New("failed to number the version")
	}
	ver, err := q.CreateCodeFilmVersion(ctx, sqlc.CreateCodeFilmVersionParams{
		FilmID: target.ID, Number: number, Source: source, VideoPath: path, VideoName: filepath.Base(in.VideoName),
		SizeBytes: st.Size(), DurationMs: int32(info.DurationMs), Width: int32(info.Width), Height: int32(info.Height),
		Poster: poster, PosterType: posterType, Srt: srt, SrtName: srtName,
		Treatment: texts["treatment"], Facts: texts["facts"], Credits: texts["credits"],
		BuildLog: b.Log, LoudnessLufs: b.LoudnessLufs, Readcheck: b.Readcheck, FolderChanges: b.FolderChanges,
		Cover: cover, CoverType: coverType,
	})
	if err != nil {
		return sqlc.CodeFilm{}, pgtype.UUID{}, fmt.Errorf("failed to save the version: %w", err)
	}
	keep = true
	_ = q.TouchCodeFilm(ctx, target.ID)
	return target, ver.ID, nil
}

// cleanText checks an optional text file (nil = absent): at most max bytes, UTF-8, a
// byte-order mark dropped, CRLF stored as LF.
func cleanText(name string, b []byte, max int) (string, string) {
	if b == nil {
		return "", ""
	}
	if len(b) > max {
		return "", "The file " + name + " is too large."
	}
	b = []byte(strings.TrimPrefix(string(b), string(rune(0xFEFF)))) // drop a byte-order mark
	if !utf8.Valid(b) {
		return "", name + " is not UTF-8 text."
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n"), ""
}

// checkPicture takes an optional poster or cover (what says which; nil = absent): a JPG or
// PNG of at most 8 MB.
func checkPicture(what string, b []byte) ([]byte, string, string) {
	if b == nil {
		return nil, "", ""
	}
	if len(b) > maxPosterBytes {
		return nil, "", "The " + what + " is larger than 8 MB."
	}
	ct := http.DetectContentType(b)
	if ct != "image/jpeg" && ct != "image/png" {
		return nil, "", "The " + what + " must be a JPG or PNG picture."
	}
	return b, ct, ""
}

// readLimited reads at most max+1 bytes (one more than allowed, so "too large" can be told).
func readLimited(r io.Reader, max int) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, int64(max)+1))
	if b == nil && err == nil {
		b = []byte{}
	}
	return b, err
}

// FilesFromDir reads a film folder's top-level files with the rules the browser's import
// uses (frontend lib/codeFilm.ts pickFilmFiles): the film is <folder>.mp4, else the largest
// top-level mp4 (never out/video.mp4, the picture without sound); the subtitles are the
// first subtitles_th*.srt, else the first .srt by name; poster.jpg|jpeg|png; cover.jpg|jpeg|png
// (the Shorts cover: cover.js is a source file, not a picture); TREATMENT.md,
// FACTS.md, CREDITS[.md|.txt]; names compared without case. Close the returned closer.
func FilesFromDir(dir, folder string) (FilmFiles, io.Closer, error) {
	var out FilmFiles
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out, nil, err
	}
	type file struct {
		name string
		size int64
	}
	var top []file
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		top = append(top, file{e.Name(), info.Size()})
	}
	lower := strings.ToLower
	named := func(names ...string) string {
		for _, f := range top {
			for _, n := range names {
				if lower(f.name) == n {
					return f.name
				}
			}
		}
		return ""
	}

	video := ""
	var mp4s []file
	for _, f := range top {
		if strings.HasSuffix(lower(f.name), ".mp4") {
			mp4s = append(mp4s, f)
			if lower(f.name) == lower(folder)+".mp4" {
				video = f.name
			}
		}
	}
	if video == "" && len(mp4s) > 0 {
		sort.SliceStable(mp4s, func(i, j int) bool { return mp4s[i].size > mp4s[j].size })
		video = mp4s[0].name
	}

	var srts []string
	for _, f := range top {
		if strings.HasSuffix(lower(f.name), ".srt") {
			srts = append(srts, f.name)
		}
	}
	sort.Strings(srts)
	srt := ""
	for _, s := range srts {
		if strings.HasPrefix(lower(s), "subtitles_th") {
			srt = s
			break
		}
	}
	if srt == "" && len(srts) > 0 {
		srt = srts[0]
	}

	read := func(name string, max int) ([]byte, error) {
		if name == "" {
			return nil, nil
		}
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return readLimited(f, max)
	}
	out.PosterName = named("poster.jpg", "poster.jpeg", "poster.png")
	out.CoverName = named("cover.jpg", "cover.jpeg", "cover.png")
	out.SrtName = srt
	out.TreatmentName = named("treatment.md")
	out.FactsName = named("facts.md")
	out.CreditsName = named("credits", "credits.md", "credits.txt")
	for _, x := range []struct {
		name string
		max  int
		dst  *[]byte
	}{
		{out.PosterName, maxPosterBytes, &out.Poster}, {out.CoverName, maxPosterBytes, &out.Cover},
		{out.SrtName, maxSrtBytes, &out.Srt},
		{out.TreatmentName, maxTextBytes, &out.Treatment}, {out.FactsName, maxTextBytes, &out.Facts},
		{out.CreditsName, maxTextBytes, &out.Credits},
	} {
		b, err := read(x.name, x.max)
		if err != nil {
			return out, nil, fmt.Errorf("read %s: %w", x.name, err)
		}
		*x.dst = b
	}
	if video == "" {
		return out, io.NopCloser(nil), nil
	}
	vf, err := os.Open(filepath.Join(dir, video))
	if err != nil {
		return out, nil, err
	}
	out.VideoName, out.Video = video, vf
	return out, vf, nil
}
