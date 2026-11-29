package images

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func solidImg(w, h int) image.Image {
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.Set(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	return im
}

func encodeImg(t *testing.T, format string, im image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	var err error
	if format == "png" {
		err = png.Encode(&b, im)
	} else {
		err = jpeg.Encode(&b, im, &jpeg.Options{Quality: 90})
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func sizeOf(t *testing.T, data []byte) (int, int, string) {
	t.Helper()
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Width, cfg.Height, format
}

func TestCropToAspect(t *testing.T) {
	tests := []struct {
		name         string
		format       string
		w, h         int // the picture
		aw, ah       int // the wanted shape
		wantW, wantH int
		wantChanged  bool
	}{
		{"the image model's 4:7 picture becomes 9:16 by cutting the sides", "jpeg", 768, 1344, 9, 16, 756, 1344, true},
		{"a PNG too tall for 1:1 is cut top and bottom", "png", 600, 800, 1, 1, 600, 600, true},
		{"a wide picture to 16:9", "jpeg", 1344, 768, 16, 9, 1344, 756, true},
		{"already the shape: untouched", "png", 720, 1280, 9, 16, 720, 1280, false},
		{"within a tenth of a percent: untouched", "jpeg", 1080, 1920, 9, 16, 1080, 1920, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := encodeImg(t, tt.format, solidImg(tt.w, tt.h))
			out, changed, err := CropToAspect(data, tt.aw, tt.ah)
			if err != nil {
				t.Fatal(err)
			}
			if changed != tt.wantChanged {
				t.Errorf("changed = %v, want %v", changed, tt.wantChanged)
			}
			w, h, format := sizeOf(t, out)
			if w != tt.wantW || h != tt.wantH || format != tt.format {
				t.Errorf("got %dx%d %s, want %dx%d %s", w, h, format, tt.wantW, tt.wantH, tt.format)
			}
			if !changed && !bytes.Equal(out, data) {
				t.Error("an untouched picture must be returned byte for byte")
			}
		})
	}
}

func TestCropKeepsTheCentre(t *testing.T) {
	// 768x1344 cut to 756x1344: 6 px come off each side, so the first kept column is x=6.
	out, _, err := CropToAspect(encodeImg(t, "png", solidImg(768, 1344)), 9, 16)
	if err != nil {
		t.Fatal(err)
	}
	im, _, err := image.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	r, _, _, _ := im.At(0, 0).RGBA()
	if got := uint8(r >> 8); got != 6 {
		t.Errorf("the first column kept is x=%d, want 6", got)
	}
}

func TestCropRefusesWhatItCannotRead(t *testing.T) {
	if _, _, err := CropToAspect([]byte("not a picture"), 9, 16); err == nil {
		t.Error("garbage must be an error")
	}
	if _, _, err := CropToAspect(encodeImg(t, "png", solidImg(10, 10)), 0, 16); err == nil {
		t.Error("a bad shape must be an error")
	}
}
