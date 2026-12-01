package clipstore

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPutOpenDelete(t *testing.T) {
	dir := t.TempDir()
	s := NewDisk(dir, nil)
	ctx := context.Background()

	path, err := s.Put(ctx, "abc-123", strings.NewReader("video bytes"))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(path) != dir {
		t.Fatalf("stored outside the folder: %s", path)
	}
	f, err := s.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	f.Close()
	if string(b) != "video bytes" {
		t.Fatalf("read back %q", b)
	}
	// Storing again replaces it.
	if _, err := s.Put(ctx, "abc-123", strings.NewReader("second")); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(path); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(path); err != nil {
		t.Fatalf("deleting twice must be fine: %v", err)
	}
	// No temp files are left behind.
	left, _ := os.ReadDir(dir)
	if len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}

func TestPutRefusesBadNamesEmptyAndHuge(t *testing.T) {
	s := NewDisk(t.TempDir(), nil)
	ctx := context.Background()
	for _, name := range []string{"", "../x", "a/b", `a\b`, "a.b"} {
		if _, err := s.Put(ctx, name, strings.NewReader("x")); err == nil {
			t.Errorf("name %q should be refused", name)
		}
	}
	if _, err := s.Put(ctx, "empty", strings.NewReader("")); err == nil {
		t.Error("an empty clip should be refused")
	}
	huge := io.LimitReader(zeros{}, MaxBytes+10)
	if _, err := s.Put(ctx, "huge", huge); !errors.Is(err, ErrTooLarge) {
		t.Errorf("want ErrTooLarge, got %v", err)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func TestDirFollowsSettingAndFallback(t *testing.T) {
	custom := t.TempDir()
	val := ""
	s := NewDisk(t.TempDir(), func(_ context.Context, key string) string {
		if key == SettingDir {
			return val
		}
		return ""
	})
	ctx := context.Background()
	if s.Dir(ctx) != s.Fallback() {
		t.Fatal("no setting: the fallback is used")
	}
	val = custom
	if s.Dir(ctx) != custom {
		t.Fatalf("setting ignored: %s", s.Dir(ctx))
	}
	path, err := s.Put(ctx, "x1", strings.NewReader("a"))
	if err != nil || filepath.Dir(path) != custom {
		t.Fatalf("put went to %s (%v)", path, err)
	}
}

func TestParseDays(t *testing.T) {
	cases := map[string]int{"": 30, "abc": 30, "0": 30, "366": 30, "1": 1, " 90 ": 90, "365": 365}
	for in, want := range cases {
		if got := ParseDays(in); got != want {
			t.Errorf("ParseDays(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestCheck(t *testing.T) {
	if err := Check(""); err != nil {
		t.Fatal(err)
	}
	if err := Check(filepath.Join(t.TempDir(), "new", "deep")); err != nil {
		t.Fatalf("a folder that can be created is fine: %v", err)
	}
	file := filepath.Join(t.TempDir(), "afile")
	_ = os.WriteFile(file, []byte("x"), 0o644)
	if err := Check(filepath.Join(file, "sub")); err == nil {
		t.Fatal("a path under a file must be refused")
	}
}
