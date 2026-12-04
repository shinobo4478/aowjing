package codefilms

// A snapshot is a zip of a film folder's SOURCE files (everything walkSource lists, the voice
// files included). An edit takes one just before Claude runs; reverting that edit puts it back.

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// maxSnapshotBytes is the most source a snapshot may hold (owner-facing limit).
const maxSnapshotBytes = 64 << 20

// zipSource zips the source files of dir.
func zipSource(dir string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	var total int64
	var werr error
	err := walkSource(dir, false, func(rel string, info fs.FileInfo) bool {
		total += info.Size()
		if total > maxSnapshotBytes {
			werr = fmt.Errorf("The film's source files are larger than %d MB, too large to keep a copy before an edit.", maxSnapshotBytes>>20)
			return false
		}
		hdr := &zip.FileHeader{Name: rel, Method: zip.Deflate, Modified: info.ModTime()}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			werr = err
			return false
		}
		f, err := os.Open(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			werr = err
			return false
		}
		_, err = io.Copy(w, f)
		f.Close()
		if err != nil {
			werr = err
			return false
		}
		return true
	})
	if err == nil {
		err = werr
	}
	if err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// safeEntry says whether a zip entry name stays inside the folder.
func safeEntry(name string) bool {
	if name == "" || strings.Contains(name, `\`) || strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
		return false
	}
	for _, p := range strings.Split(name, "/") {
		if p == ".." {
			return false
		}
	}
	return true
}

// restoreSource puts the zip's files back into dir and deletes the source files that are not in it.
func restoreSource(dir string, zipBytes []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return errors.New("The saved copy of the folder could not be read: " + err.Error())
	}
	for _, f := range zr.File {
		if !safeEntry(f.Name) {
			return fmt.Errorf("The saved copy holds a file name that is not allowed: %q.", f.Name)
		}
	}
	keep := map[string]bool{}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		keep[f.Name] = true
		dst := filepath.Join(dir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		// A file that already holds the same bytes is left alone, so its time does not change and the
		// edit's list of changed files names only what the restore really changed.
		if cur, err := os.ReadFile(dst); err == nil && bytes.Equal(cur, data) {
			continue
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
		_ = os.Chtimes(dst, f.Modified, f.Modified)
	}
	var stale []string
	_ = walkSource(dir, false, func(rel string, _ fs.FileInfo) bool {
		if !keep[rel] {
			stale = append(stale, rel)
		}
		return true
	})
	for _, rel := range stale {
		_ = os.Remove(filepath.Join(dir, filepath.FromSlash(rel)))
	}
	return nil
}
