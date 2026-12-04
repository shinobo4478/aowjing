package codefilms

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
)

func mkBox(typ string, content ...[]byte) []byte {
	body := bytes.Join(content, nil)
	b := make([]byte, 8, 8+len(body))
	binary.BigEndian.PutUint32(b, uint32(8+len(body)))
	copy(b[4:], typ)
	return append(b, body...)
}

func u32(v uint32) []byte { b := make([]byte, 4); binary.BigEndian.PutUint32(b, v); return b }
func u64(v uint64) []byte { b := make([]byte, 8); binary.BigEndian.PutUint64(b, v); return b }

// testMP4 builds the header boxes of an MP4: a video track of w×h and a sound track, ms long.
// version 1 uses the 64-bit mvhd/tkhd layout.
func testMP4(ms, w, h int, version byte) []byte {
	var mvhd []byte
	if version == 1 {
		mvhd = bytes.Join([][]byte{{1, 0, 0, 0}, u64(0), u64(0), u32(1000), u64(uint64(ms)), make([]byte, 80)}, nil)
	} else {
		mvhd = bytes.Join([][]byte{{0, 0, 0, 0}, u32(0), u32(0), u32(600), u32(uint32(ms * 600 / 1000)), make([]byte, 80)}, nil)
	}
	tkhd := func(w, h int) []byte {
		pre := 76
		head := []byte{version, 0, 0, 3}
		if version == 1 {
			pre = 88
		}
		b := make([]byte, pre+8)
		copy(b, head)
		binary.BigEndian.PutUint32(b[pre:], uint32(w)<<16)
		binary.BigEndian.PutUint32(b[pre+4:], uint32(h)<<16)
		return b
	}
	hdlr := func(t string) []byte {
		return mkBox("hdlr", []byte{0, 0, 0, 0}, u32(0), []byte(t), make([]byte, 13))
	}
	sound := mkBox("trak", mkBox("tkhd", tkhd(0, 0)), mkBox("mdia", hdlr("soun")))
	video := mkBox("trak", mkBox("tkhd", tkhd(w, h)), mkBox("mdia", mkBox("mdhd", make([]byte, 24)), hdlr("vide")))
	return bytes.Join([][]byte{
		mkBox("ftyp", []byte("isom"), u32(512)),
		mkBox("mdat", make([]byte, 100)),
		mkBox("moov", mkBox("mvhd", mvhd), sound, video),
	}, nil)
}

func TestReadMP4(t *testing.T) {
	for _, v := range []byte{0, 1} {
		b := testMP4(60040, 1080, 1920, v)
		info, err := ReadMP4(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			t.Fatalf("v%d: %v", v, err)
		}
		if info.DurationMs != 60040 || info.Width != 1080 || info.Height != 1920 {
			t.Fatalf("v%d: got %+v", v, info)
		}
	}
}

func TestReadMP4RefusesOtherFiles(t *testing.T) {
	for _, b := range [][]byte{[]byte("not a video at all"), mkBox("ftyp", []byte("isom")), {}} {
		if _, err := ReadMP4(bytes.NewReader(b), int64(len(b))); err == nil {
			t.Fatalf("%q: want an error", b)
		}
	}
}

// The owner's real film, when this machine has it (60 s, 1080×1920).
func TestReadMP4OwnersFilm(t *testing.T) {
	const path = `H:\Workspace\opuscar-project\mars-water\mars-water.mp4`
	f, err := os.Open(path)
	if err != nil {
		t.Skip("the mars-water film is not on this machine")
	}
	defer f.Close()
	st, _ := f.Stat()
	info, err := ReadMP4(f, st.Size())
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 1080 || info.Height != 1920 || info.DurationMs < 55000 || info.DurationMs > 65000 {
		t.Fatalf("got %+v", info)
	}
	t.Logf("mars-water: %+v", info)
}
