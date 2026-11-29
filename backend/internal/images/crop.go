package images

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"math"
)

// cropTolerance: a picture whose shape is within this of the wanted one is left as it is (no
// re-encoding for a pixel or two).
const cropTolerance = 0.001

// jpegQuality for a re-encoded JPEG: high, since the picture is only trimmed.
const jpegQuality = 95

// CropToAspect trims a picture (JPEG or PNG) to exactly w:h by cutting the sides or the top and
// bottom equally. Nothing is resampled: it only removes rows or columns, so a 768x1344 picture (4:7) is cut
// to 756x1344 (9:16) by 6 px each side. The same format is written back. A picture already in the shape
// (within a tenth of a percent) is returned unchanged, with changed false.
func CropToAspect(data []byte, w, h int) (out []byte, changed bool, err error) {
	if w <= 0 || h <= 0 {
		return nil, false, errors.New("images: bad shape")
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false, errors.New("images: the picture could not be read")
	}
	b := img.Bounds()
	have := float64(b.Dx()) / float64(b.Dy())
	want := float64(w) / float64(h)
	if math.Abs(have-want)/want <= cropTolerance {
		return data, false, nil
	}

	// The biggest rectangle of the wanted shape that fits, centred.
	cw, ch := b.Dx(), b.Dy()
	if have > want { // too wide: cut the sides
		cw = int(math.Round(float64(b.Dy()) * want))
	} else { // too tall: cut top and bottom
		ch = int(math.Round(float64(b.Dx()) / want))
	}
	if cw < 1 || ch < 1 {
		return nil, false, errors.New("images: nothing is left after cutting")
	}
	x0 := b.Min.X + (b.Dx()-cw)/2
	y0 := b.Min.Y + (b.Dy()-ch)/2
	sub, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return nil, false, errors.New("images: this picture type cannot be cut")
	}
	cropped := sub.SubImage(image.Rect(x0, y0, x0+cw, y0+ch))

	var buf bytes.Buffer
	switch format {
	case "jpeg":
		err = jpeg.Encode(&buf, cropped, &jpeg.Options{Quality: jpegQuality})
	case "png":
		err = png.Encode(&buf, cropped)
	default:
		return nil, false, errors.New("images: only JPEG and PNG can be cut")
	}
	if err != nil {
		return nil, false, err
	}
	return buf.Bytes(), true, nil
}
