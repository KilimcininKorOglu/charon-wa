//go:build cgo

package helper

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"mime/multipart"
	"net/textproto"
	"runtime"
	"strings"
	"testing"
)

// uploadedFile is an uploaded file in memory.
type uploadedFile struct{ *bytes.Reader }

func (uploadedFile) Close() error { return nil }

// pngHeader returns a PNG that declares the given size and holds no pixels. A
// decoder reserves the memory of the whole image before it reads the pixels.
func pngHeader(width, height uint32) []byte {
	chunk := func(name string, data []byte) []byte {
		body := append([]byte(name), data...)
		out := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
		return binary.BigEndian.AppendUint32(append(out, body...), crc32.ChecksumIEEE(body))
	}
	size := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, width), height)
	out := []byte("\x89PNG\r\n\x1a\n")
	out = append(out, chunk("IHDR", append(size, 8, 3, 0, 0, 0))...) // 8 bit, palette
	out = append(out, chunk("PLTE", []byte{0, 0, 0})...)
	return append(out, chunk("IDAT", []byte{0x78, 0x9c})...)
}

// icon wraps an image in an ICO file whose directory declares 32x32 pixels.
func icon(embedded []byte) []byte {
	out := []byte{0, 0, 1, 0, 1, 0, 32, 32, 0, 0, 1, 0, 32, 0}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(embedded)))
	out = binary.LittleEndian.AppendUint32(out, 22)
	return append(out, embedded...)
}

// bitmapHeader returns the header of a bitmap inside an ICO file.
func bitmapHeader(width, height uint32) []byte {
	out := binary.LittleEndian.AppendUint32(nil, 40)
	out = binary.LittleEndian.AppendUint32(out, width)
	out = binary.LittleEndian.AppendUint32(out, height*2)
	return append(append(out, 1, 0, 32, 0), make([]byte, 64)...)
}

func process(data []byte, contentType string) ([]byte, error) {
	header := &multipart.FileHeader{Header: textproto.MIMEHeader{"Content-Type": {contentType}}}
	return CompressAndResize(uploadedFile{bytes.NewReader(data)}, header)
}

// A small upload can declare a huge image. The server must refuse it before it
// reserves the memory, whatever the file claims elsewhere.
func TestHugeImageIsRefusedBeforeItIsDecoded(t *testing.T) {
	for name, tc := range map[string]struct {
		data        []byte
		contentType string
	}{
		"PNG":                        {pngHeader(12000, 12000), "image/png"},
		"PNG inside an ICO":          {icon(pngHeader(12000, 12000)), "image/x-icon"},
		"bitmap inside an ICO":       {icon(bitmapHeader(12000, 12000)), "image/x-icon"},
		"bitmap of the largest size": {icon(bitmapHeader(0xFFFFFFFF, 0x7FFFFFFF)), "image/x-icon"},
	} {
		t.Run(name, func(t *testing.T) {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, err := process(tc.data, tc.contentType)
			runtime.ReadMemStats(&after)

			if err == nil || !strings.Contains(err.Error(), "decompression bomb") {
				t.Errorf("error = %v, want a refusal because of the size", err)
			}
			if used := (after.TotalAlloc - before.TotalAlloc) >> 20; used > 5 {
				t.Errorf("the refusal used %d MB", used)
			}
		})
	}
}

// The check must let ordinary images pass.
func TestOrdinaryImagesAreAccepted(t *testing.T) {
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 2048, 1000))); err != nil {
		t.Fatal(err)
	}
	for contentType, data := range map[string][]byte{
		"image/png":    picture.Bytes(),
		"image/x-icon": icon(picture.Bytes()),
	} {
		result, err := process(data, contentType)
		if err != nil {
			t.Errorf("%s: %v", contentType, err)
			continue
		}
		config, format, err := image.DecodeConfig(bytes.NewReader(result))
		if err != nil || format != "webp" || config.Width != 1024 || config.Height != 500 {
			t.Errorf("%s: result is %s %dx%d (%v), want webp 1024x500", contentType, format, config.Width, config.Height, err)
		}
	}
}
