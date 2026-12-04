package codefilms

import (
	"encoding/binary"
	"errors"
	"io"
)

// MP4Info is what the film page shows about a video file, read from its header
// boxes (no ffprobe: the api may run where ffmpeg is not installed).
type MP4Info struct {
	DurationMs int
	Width      int
	Height     int
}

var errNotMP4 = errors.New("not an MP4 file (no moov box)")

// box is one MP4 box: its type and where its content starts and ends in the file.
type box struct {
	typ        string
	start, end int64 // content (after the header)
}

// readBoxes lists the boxes between from and to. A box that runs past `to` ends the list.
func readBoxes(r io.ReaderAt, from, to int64) ([]box, error) {
	var out []box
	hdr := make([]byte, 16)
	for pos := from; pos+8 <= to; {
		if _, err := r.ReadAt(hdr[:8], pos); err != nil {
			return out, err
		}
		size := int64(binary.BigEndian.Uint32(hdr[:4]))
		typ := string(hdr[4:8])
		head := int64(8)
		switch size {
		case 0: // runs to the end
			size = to - pos
		case 1: // 64-bit size follows
			if _, err := r.ReadAt(hdr[8:16], pos+8); err != nil {
				return out, err
			}
			size = int64(binary.BigEndian.Uint64(hdr[8:16]))
			head = 16
		}
		if size < head || pos+size > to {
			break
		}
		out = append(out, box{typ: typ, start: pos + head, end: pos + size})
		pos += size
	}
	return out, nil
}

func find(boxes []box, typ string) (box, bool) {
	for _, b := range boxes {
		if b.typ == typ {
			return b, true
		}
	}
	return box{}, false
}

func readAt(r io.ReaderAt, off int64, n int) ([]byte, error) {
	b := make([]byte, n)
	_, err := r.ReadAt(b, off)
	return b, err
}

// ReadMP4 reads the length (mvhd) and the picture size (tkhd of the video track) of an MP4 file of `size` bytes.
func ReadMP4(r io.ReaderAt, size int64) (MP4Info, error) {
	var info MP4Info
	top, err := readBoxes(r, 0, size)
	if err != nil && len(top) == 0 {
		return info, err
	}
	moov, ok := find(top, "moov")
	if !ok {
		return info, errNotMP4
	}
	inner, err := readBoxes(r, moov.start, moov.end)
	if err != nil {
		return info, err
	}
	if mvhd, ok := find(inner, "mvhd"); ok {
		b, err := readAt(r, mvhd.start, 32)
		if err != nil {
			return info, err
		}
		var scale, dur uint64
		if b[0] == 1 {
			scale = uint64(binary.BigEndian.Uint32(b[20:24]))
			dur = binary.BigEndian.Uint64(b[24:32])
		} else {
			scale = uint64(binary.BigEndian.Uint32(b[12:16]))
			dur = uint64(binary.BigEndian.Uint32(b[16:20]))
		}
		if scale > 0 {
			info.DurationMs = int(dur * 1000 / scale)
		}
	}
	for _, t := range inner {
		if t.typ != "trak" {
			continue
		}
		parts, err := readBoxes(r, t.start, t.end)
		if err != nil {
			continue
		}
		if !isVideoTrack(r, parts) {
			continue
		}
		tkhd, ok := find(parts, "tkhd")
		if !ok {
			continue
		}
		v, err := readAt(r, tkhd.start, 1)
		if err != nil {
			continue
		}
		// width/height are 16.16 fixed point, the last 8 bytes of tkhd (v0: offset 76, v1: 88).
		off := int64(76)
		if v[0] == 1 {
			off = 88
		}
		wh, err := readAt(r, tkhd.start+off, 8)
		if err != nil {
			continue
		}
		info.Width = int(binary.BigEndian.Uint32(wh[0:4]) >> 16)
		info.Height = int(binary.BigEndian.Uint32(wh[4:8]) >> 16)
		break
	}
	return info, nil
}

// isVideoTrack: the track's mdia/hdlr handler type is "vide".
func isVideoTrack(r io.ReaderAt, trak []box) bool {
	mdia, ok := find(trak, "mdia")
	if !ok {
		return false
	}
	parts, err := readBoxes(r, mdia.start, mdia.end)
	if err != nil {
		return false
	}
	hdlr, ok := find(parts, "hdlr")
	if !ok {
		return false
	}
	b, err := readAt(r, hdlr.start+8, 4)
	return err == nil && string(b) == "vide"
}
