// Package clipstore keeps a COPY of each finished clip, always with an expiry
// (owner's rule, 2026-11-30): fal links die after about 7 days, so the worker
// downloads the clip while the link works.
//
// The place is chosen in Settings ("clipStoreDir"), else the CLIP_STORE_DIR
// environment variable, else ./data/clips. Each stored clip records its own
// ABSOLUTE path, so changing the folder never loses a clip stored earlier: old
// files stay where they are until they expire.
//
// Store is the small interface the callers use; DiskStore is the only
// implementation today. An R2/S3 one can replace it at go-live without
// touching the callers.
package clipstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	// SettingDir and SettingDays are the keys in the settings table.
	SettingDir  = "clipStoreDir"
	SettingDays = "clipRetentionDays"

	DefaultDays = 30
	MinDays     = 1
	MaxDays     = 365

	// MaxBytes caps one clip (a 30 s 720p clip is a few MB; this only stops a runaway download).
	MaxBytes = 300 << 20
)

// ErrTooLarge is returned by Put when the clip is over MaxBytes.
var ErrTooLarge = errors.New("clip is larger than the store allows")

// Store keeps clip files. Put returns the path to record on the row.
type Store interface {
	Put(ctx context.Context, name string, r io.Reader) (path string, err error)
	Open(path string) (*os.File, error)
	Delete(path string) error
}

// SettingReader reads one value of the settings table ("" when missing).
type SettingReader func(ctx context.Context, key string) string

// DiskStore writes to a folder on the local disk. The folder is looked up on
// every call, so a change in Settings applies at once, with no restart.
type DiskStore struct {
	fallback string
	setting  SettingReader
}

// NewDisk makes a DiskStore. fallback is the folder used when Settings has none.
func NewDisk(fallback string, setting SettingReader) *DiskStore {
	if strings.TrimSpace(fallback) == "" {
		fallback = filepath.Join("data", "clips")
	}
	return &DiskStore{fallback: fallback, setting: setting}
}

// Dir is the folder new clips go to (absolute).
func (d *DiskStore) Dir(ctx context.Context) string {
	dir := ""
	if d.setting != nil {
		dir = strings.TrimSpace(d.setting(ctx, SettingDir))
	}
	if dir == "" {
		dir = d.fallback
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

// Fallback is the folder used while Settings holds none (absolute).
func (d *DiskStore) Fallback() string {
	if abs, err := filepath.Abs(d.fallback); err == nil {
		return abs
	}
	return d.fallback
}

// Days is how long a new clip is kept.
func (d *DiskStore) Days(ctx context.Context) int {
	if d.setting == nil {
		return DefaultDays
	}
	return ParseDays(d.setting(ctx, SettingDays))
}

// ParseDays turns the setting text into a number of days, the default when it is empty or out of range.
func ParseDays(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < MinDays || n > MaxDays {
		return DefaultDays
	}
	return n
}

// Until is when a clip stored now expires.
func (d *DiskStore) Until(ctx context.Context) time.Time {
	return time.Now().Add(time.Duration(d.Days(ctx)) * 24 * time.Hour)
}

// Check makes sure dir can be created and written to. Settings calls it before
// saving a new location, so a typo is refused at once instead of failing every clip.
func Check(dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("cannot create that folder: %w", err)
	}
	f, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return fmt.Errorf("cannot write to that folder: %w", err)
	}
	name := f.Name()
	_ = f.Close()
	return os.Remove(name)
}

// Put writes r to <dir>/<name>.mp4 through a temp file, so a half-written clip never
// has its final name. name is a generation id (letters, digits, '-').
func (d *DiskStore) Put(ctx context.Context, name string, r io.Reader) (string, error) {
	if !safeName(name) {
		return "", fmt.Errorf("bad clip name %q", name)
	}
	dir := d.Dir(ctx)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".part-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = tmp.Close(); _ = os.Remove(tmpName) }

	n, err := io.Copy(tmp, io.LimitReader(r, MaxBytes+1))
	if err != nil {
		cleanup()
		return "", err
	}
	if n > MaxBytes {
		cleanup()
		return "", ErrTooLarge
	}
	if n == 0 {
		cleanup()
		return "", errors.New("the clip was empty")
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	final := filepath.Join(dir, name+".mp4")
	// Windows cannot rename over an existing file: remove first (a re-store of the same clip).
	_ = os.Remove(final)
	if err := os.Rename(tmpName, final); err != nil {
		_ = os.Remove(tmpName)
		return "", err
	}
	return final, nil
}

// Open opens a stored file for reading.
func (d *DiskStore) Open(path string) (*os.File, error) { return os.Open(path) }

// Delete removes a stored file; one that is already gone is not an error.
func (d *DiskStore) Delete(path string) error {
	if path == "" {
		return nil
	}
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func safeName(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// Info is what a clip's JSON says about its stored copy: the route that serves it
// (only while the file exists and has not expired), when it expires (RFC 3339) and
// whether it HAS expired ("file expired": the row stays, the copy is gone).
// A clip that was never stored gives "", "", false.
func Info(generationID, path string, until pgtype.Timestamptz) (url, untilText string, expired bool) {
	if !until.Valid {
		return "", "", false
	}
	untilText = until.Time.UTC().Format(time.RFC3339)
	if path == "" || !until.Time.After(time.Now()) {
		return "", untilText, true
	}
	return "/generations/" + generationID + "/video", untilText, false
}
