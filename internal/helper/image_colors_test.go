//go:build cgo

package helper

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/vegidio/webp-go"
)

// fillNRGBA returns a square picture of one color.
func fillNRGBA(width int, fill color.NRGBA) *image.NRGBA {
	picture := image.NewNRGBA(image.Rect(0, 0, width, width))
	for i := 0; i < len(picture.Pix); i += 4 {
		copy(picture.Pix[i:], []byte{fill.R, fill.G, fill.B, fill.A})
	}
	return picture
}

// storedColor uploads the file and returns the color that a browser reads in its middle.
func storedColor(t *testing.T, file []byte, contentType string) color.NRGBA {
	t.Helper()
	stored, err := process(file, contentType)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := webp.Decode(bytes.NewReader(stored))
	if err != nil {
		t.Fatal(err)
	}
	// The library stores the colors of the file, which are not multiplied with alpha, in
	// this type.
	picture, ok := decoded.(*image.RGBA)
	if !ok {
		t.Fatalf("decoded type = %T", decoded)
	}
	middle := picture.Rect.Dx() / 2
	pixel := picture.Pix[picture.PixOffset(middle, middle):]
	return color.NRGBA{R: pixel[0], G: pixel[1], B: pixel[2], A: pixel[3]}
}

func near(a, b color.NRGBA) bool {
	const tolerance = 6 // WebP is lossy
	for _, pair := range [][2]uint8{{a.R, b.R}, {a.G, b.G}, {a.B, b.B}, {a.A, b.A}} {
		if difference := int(pair[0]) - int(pair[1]); difference > tolerance || difference < -tolerance {
			return false
		}
	}
	return true
}

// A logo has soft edges and shadows. They must not get darker, whatever format and size
// the file has.
func TestUploadKeepsTheColorsOfTransparentPixels(t *testing.T) {
	for _, fill := range []color.NRGBA{{240, 200, 160, 128}, {240, 200, 160, 255}, {30, 90, 220, 60}} {
		for _, width := range []int{200, 2000} {
			picture := fillNRGBA(width, fill)
			var pngFile, webpFile bytes.Buffer
			if err := png.Encode(&pngFile, picture); err != nil {
				t.Fatal(err)
			}
			// The encoder copies the bytes of an image.RGBA, and libwebp wants these colors.
			bytesForLibwebp := &image.RGBA{Pix: picture.Pix, Stride: picture.Stride, Rect: picture.Rect}
			if err := webp.Encode(&webpFile, bytesForLibwebp, &webp.Options{Quality: 100}); err != nil {
				t.Fatal(err)
			}
			for contentType, file := range map[string][]byte{"image/png": pngFile.Bytes(), "image/webp": webpFile.Bytes()} {
				if got := storedColor(t, file, contentType); !near(got, fill) {
					t.Errorf("%s with %d pixels: color = %v, want %v", contentType, width, got, fill)
				}
			}
		}
	}
}
