//go:build cgo

package helper

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"testing"
)

// turnedPhoto returns a JPEG of 400x200 stored pixels, red on the left and blue on the
// right, whose EXIF orientation 6 tells a viewer to turn it clockwise.
func turnedPhoto(t *testing.T) []byte {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 400, 200))
	draw.Draw(picture, image.Rect(0, 0, 200, 200), image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	draw.Draw(picture, image.Rect(200, 0, 400, 200), image.NewUniform(color.RGBA{B: 255, A: 255}), image.Point{}, draw.Src)
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, picture, nil); err != nil {
		t.Fatal(err)
	}
	exif := []byte("\xFF\xE1\x00\x22Exif\x00\x00MM\x00\x2A\x00\x00\x00\x08" + // segment, big endian, first directory
		"\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00") // one entry: orientation 6
	data := encoded.Bytes()
	return append(append(append([]byte{}, data[:2]...), exif...), data[2:]...)
}

// A phone stores a portrait photo as landscape pixels with a note to turn it. The
// result has no such note, so its pixels must stand upright, as viewers show the photo.
func TestPhonePhotoStandsUpright(t *testing.T) {
	for _, contentType := range []string{"image/jpeg", "application/octet-stream"} {
		result, err := process(turnedPhoto(t), contentType)
		if err != nil {
			t.Fatal(err)
		}
		picture, _, err := image.Decode(bytes.NewReader(result))
		if err != nil {
			t.Fatal(err)
		}
		if size := picture.Bounds().Size(); size != image.Pt(200, 400) {
			t.Errorf("%s: size = %v, want 200x400", contentType, size)
			continue
		}
		topRed, _, topBlue, _ := picture.At(100, 50).RGBA()
		bottomRed, _, bottomBlue, _ := picture.At(100, 350).RGBA()
		if topRed < topBlue || bottomBlue < bottomRed {
			t.Errorf("%s: the photo is upside down", contentType)
		}
	}
}
