package youtube

import (
	"strings"
	"testing"
)

func TestStatusPartSendsTheSyntheticDisclosureOnlyWhenSet(t *testing.T) {
	if _, ok := (videoMeta{Privacy: "private"}).statusPart()["containsSyntheticMedia"]; ok {
		t.Fatal("a generation upload (no choice made) must not send the field")
	}
	yes, no := true, false
	if v := (videoMeta{Privacy: "private", Synthetic: &yes}).statusPart()["containsSyntheticMedia"]; v != true {
		t.Fatalf("got %v", v)
	}
	if v := (videoMeta{Privacy: "private", Synthetic: &no}).statusPart()["containsSyntheticMedia"]; v != false {
		t.Fatalf("got %v", v)
	}
}

func TestMetaProblem(t *testing.T) {
	ok := []struct{ title, desc, privacy string }{
		{"น้ำบนดาวอังคาร (Water on Mars)", "คำอธิบาย", "private"},
		{strings.Repeat("ก", 100), strings.Repeat("ก", 1666), "public"}, // 100 letters; 4998 bytes
	}
	for _, c := range ok {
		if p := metaProblem(c.title, c.desc, c.privacy); p != "" {
			t.Errorf("%q refused: %s", c.title, p)
		}
	}
	bad := []struct{ title, desc, privacy string }{
		{"", "", "private"},
		{strings.Repeat("ก", 101), "", "private"},
		{"a <b>", "", "private"},
		{"t", "x > y", "private"},
		{"t", strings.Repeat("ก", 1667), "private"}, // 5001 bytes
		{"t", "", "friends"},
	}
	for _, c := range bad {
		if metaProblem(c.title, c.desc, c.privacy) == "" {
			t.Errorf("accepted %q / %d bytes / %q", c.title, len(c.desc), c.privacy)
		}
	}
}
