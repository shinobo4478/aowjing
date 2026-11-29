package audiopad

import (
	"bytes"
	"errors"
	"testing"
)

// id3 is a minimal ID3v2.4 tag with a 4-byte body, as ElevenLabs files start.
var id3 = []byte{'I', 'D', '3', 4, 0, 0, 0, 0, 0, 4, 1, 2, 3, 4}

// realFrame is a 128 kbps / 44.1 kHz / mono MPEG-1 Layer III frame (header FF FB 90 C4), 417 bytes
// without padding, filled with a marker so it can be found again.
func realFrame() []byte {
	f := bytes.Repeat([]byte{0xAA}, 417)
	copy(f, []byte{0xFF, 0xFB, 0x90, 0xC4})
	return f
}

func TestPrependSilenceMP3(t *testing.T) {
	audio := append(append([]byte{}, id3...), realFrame()...)
	out, err := PrependSilenceMP3(audio, 400)
	if err != nil {
		t.Fatal(err)
	}
	// 400 ms at 44.1 kHz is 15.3 frames of 1152 samples: 16 frames of 417 bytes.
	const frames, frameLen = 16, 417
	if want := len(audio) + frames*frameLen; len(out) != want {
		t.Fatalf("length = %d, want %d", len(out), want)
	}
	if !bytes.Equal(out[:len(id3)], id3) {
		t.Error("the ID3 tag must stay first")
	}
	for i := 0; i < frames; i++ {
		f := out[len(id3)+i*frameLen : len(id3)+(i+1)*frameLen]
		if !bytes.Equal(f[:4], []byte{0xFF, 0xFB, 0x90, 0xC4}) {
			t.Fatalf("silent frame %d header = % x", i, f[:4])
		}
		if !bytes.Equal(f[4:], make([]byte, frameLen-4)) {
			t.Fatalf("silent frame %d has data in it", i)
		}
	}
	if !bytes.Equal(out[len(id3)+frames*frameLen:], realFrame()) {
		t.Error("the real audio must follow the silence unchanged")
	}
}

func TestPrependSilenceClearsThePaddingBit(t *testing.T) {
	f := realFrame()
	f[2] |= 0x02 // the real frame is padded (418 bytes in a real file)
	out, err := PrependSilenceMP3(f, 10)
	if err != nil {
		t.Fatal(err)
	}
	if out[2]&0x02 != 0 {
		t.Errorf("the silent frame must not be padded; header = % x", out[:4])
	}
}

func TestPrependSilenceNoTagAndZero(t *testing.T) {
	f := realFrame()
	if out, _ := PrependSilenceMP3(f, 0); !bytes.Equal(out, f) {
		t.Error("0 ms must return the data unchanged")
	}
	out, err := PrependSilenceMP3(f, 1)
	if err != nil || len(out) != 2*417 {
		t.Errorf("1 ms must add one frame without a tag: len %d, err %v", len(out), err)
	}
}

func TestPrependSilenceRefusesWhatItDoesNotKnow(t *testing.T) {
	for name, data := range map[string][]byte{
		"empty":       nil,
		"text":        []byte("not an mp3 at all"),
		"mpeg2":       {0xFF, 0xF3, 0x90, 0xC4, 0, 0, 0, 0}, // version bits 10
		"crc":         {0xFF, 0xFA, 0x90, 0xC4, 0, 0, 0, 0}, // protection bit clear: CRC follows
		"free format": {0xFF, 0xFB, 0x00, 0xC4, 0, 0, 0, 0}, // bitrate index 0
		"tag only":    append([]byte{}, id3...),
	} {
		if _, err := PrependSilenceMP3(data, 400); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: err = %v, want ErrUnsupported", name, err)
		}
	}
}

func TestSilenceMs(t *testing.T) {
	// 16 frames * 1152 samples / 44100 Hz = 417.96 ms
	if got := SilenceMs(400, 44100); got != 417 {
		t.Errorf("SilenceMs(400, 44100) = %d, want 417", got)
	}
	if SilenceMs(0, 44100) != 0 {
		t.Error("0 ms is 0")
	}
}
