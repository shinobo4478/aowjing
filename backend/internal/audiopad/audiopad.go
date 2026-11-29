// Package audiopad puts a stretch of silence in front of an MP3 without decoding it.
//
// It exists for talking shots: a lip-sync model starts articulating at once when the audio
// starts with a word, so the first frame already shows a rounded mouth that is not in the
// starting picture. A short lead-in of silence lets the face settle first. There is no ffmpeg
// in this project, so the silence is built from valid, all-zero MP3 frames of the same format
// as the voice-over (an MPEG-1 Layer III frame whose side info and main data are zero decodes
// to silence) and placed before the first real frame.
package audiopad

import (
	"errors"
	"fmt"
)

// ErrUnsupported means the data is not an MP3 this package knows how to pad: only MPEG-1
// Layer III without CRC, which is what ElevenLabs returns (mp3_44100_128).
var ErrUnsupported = errors.New("audiopad: not an MPEG-1 Layer III stream without CRC")

// samplesPerFrame is the length of one MPEG-1 Layer III frame.
const samplesPerFrame = 1152

var (
	// kbps by bitrate index for MPEG-1 Layer III (0 = free, 15 = bad).
	bitrates = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	// Hz by sampling-rate index for MPEG-1 (3 = reserved).
	sampleRates = [4]int{44100, 48000, 32000, 0}
)

// PrependSilenceMP3 returns data with at least ms milliseconds of silence before the first audio
// frame (rounded up to whole frames, about 26 ms each). An ID3v2 tag at the start stays first. The
// silence has the same bitrate, sample rate and channel mode as the first real frame, so the
// stream stays uniform. ms <= 0 returns data unchanged.
func PrependSilenceMP3(data []byte, ms int) ([]byte, error) {
	if ms <= 0 {
		return data, nil
	}
	start := id3Length(data)
	if start+4 > len(data) {
		return nil, ErrUnsupported
	}
	h := data[start : start+4]
	// Frame sync (11 bits), MPEG-1 (version bits 11), Layer III (layer bits 01), no CRC (bit set).
	if h[0] != 0xFF || h[1]&0xE0 != 0xE0 || (h[1]>>3)&3 != 3 || (h[1]>>1)&3 != 1 || h[1]&1 != 1 {
		return nil, ErrUnsupported
	}
	kbps := bitrates[h[2]>>4]
	rate := sampleRates[(h[2]>>2)&3]
	if kbps == 0 || rate == 0 {
		return nil, ErrUnsupported
	}

	// One silent frame: the real header with the padding bit cleared (so the length is the plain
	// 144 * bitrate / rate), then zeros for the side info and the main data.
	frameLen := 144 * kbps * 1000 / rate
	if frameLen < 8 {
		return nil, fmt.Errorf("audiopad: frame of %d bytes", frameLen)
	}
	frame := make([]byte, frameLen)
	copy(frame, h)
	frame[2] &^= 0x02

	n := (ms*rate + 1000*samplesPerFrame - 1) / (1000 * samplesPerFrame) // frames, rounded up
	out := make([]byte, 0, len(data)+n*frameLen)
	out = append(out, data[:start]...)
	for i := 0; i < n; i++ {
		out = append(out, frame...)
	}
	return append(out, data[start:]...), nil
}

// SilenceMs is the length of silence PrependSilenceMP3 adds for a requested ms with this
// frame format, so a caller can account for the real length.
func SilenceMs(ms, rate int) int {
	if ms <= 0 || rate <= 0 {
		return 0
	}
	n := (ms*rate + 1000*samplesPerFrame - 1) / (1000 * samplesPerFrame)
	return n * samplesPerFrame * 1000 / rate
}

// id3Length is the size of an ID3v2 tag at the start of data (0 when there is none).
func id3Length(data []byte) int {
	if len(data) < 10 || string(data[:3]) != "ID3" {
		return 0
	}
	// The size is four 7-bit bytes (synchsafe), not counting the 10-byte header.
	size := int(data[6]&0x7F)<<21 | int(data[7]&0x7F)<<14 | int(data[8]&0x7F)<<7 | int(data[9]&0x7F)
	n := 10 + size
	if data[5]&0x10 != 0 { // a footer follows the tag
		n += 10
	}
	if n > len(data) {
		return len(data)
	}
	return n
}
