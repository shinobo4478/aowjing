package generations

import (
	"bytes"
	"testing"
)

func TestLeadInPadsAnMP3AndLeavesOtherDataAlone(t *testing.T) {
	frame := bytes.Repeat([]byte{0xAA}, 417)
	copy(frame, []byte{0xFF, 0xFB, 0x90, 0xC4})

	out, ct := leadIn(frame, "audio/mpeg")
	if ct != "audio/mpeg" || len(out) <= len(frame) || !bytes.HasSuffix(out, frame) {
		t.Errorf("an MP3 must get silence in front and keep its own bytes at the end (len %d -> %d)", len(frame), len(out))
	}

	other := []byte("RIFF....WAVEfmt ")
	out, ct = leadIn(other, "audio/wav")
	if !bytes.Equal(out, other) || ct != "audio/wav" {
		t.Error("data that is not an MP3 must go unchanged")
	}
}
