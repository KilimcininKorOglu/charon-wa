//go:build cgo

package helper

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/textproto"
	"slices"
	"strings"
	"testing"
	"time"
)

// jpegHeader returns a JPEG with three components that holds no pixels. start is
// the marker of the frame: 0xC0 for a baseline and 0xC2 for a progressive image.
// luma holds the sampling factors of the brightness.
func jpegHeader(start, luma byte, width, height uint16) []byte {
	out := []byte{0xFF, 0xD8, 0xFF, start, 0, 17, 8}
	out = binary.BigEndian.AppendUint16(out, height)
	out = binary.BigEndian.AppendUint16(out, width)
	out = append(out, 3, 1, luma, 0, 2, 0x11, 0, 3, 0x11, 0)
	return append(out, 0xFF, 0xDA, 0, 12, 3, 1, 0, 2, 0, 3, 0, 0, 0, 0)
}

// deepPNG returns a PNG with 16 bits per channel.
func deepPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewNRGBA64(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// The limit is 50 MB for the decoded image. A 16-bit PNG needs 8 bytes for each
// pixel. The decoder of a progressive JPEG also keeps 4 bytes for each sample,
// which makes 16 bytes without and 10 bytes with the usual subsampling.
func TestLimitCountsTheMemoryOfTheDecoder(t *testing.T) {
	// The decoder skips bytes that are no marker, so they must not hide the frame.
	hidden := slices.Insert(jpegHeader(0xC2, 0x11, 3600, 3600), 2, 0x00, 0x00, 0xFF)
	for name, tc := range map[string]struct {
		data        []byte
		contentType string
		tooLarge    bool
	}{
		"16-bit PNG of 100 MB":              {deepPNG(t, 3600, 3600), "image/png", true},
		"16-bit PNG inside an ICO":          {icon(deepPNG(t, 3600, 3600)), "image/x-icon", true},
		"16-bit PNG of 32 MB":               {deepPNG(t, 2000, 2000), "image/png", false},
		"progressive JPEG of 198 MB":        {jpegHeader(0xC2, 0x11, 3600, 3600), "image/jpeg", true},
		"progressive JPEG after other data": {hidden, "image/jpeg", true},
		"progressive JPEG of 58 MB":         {jpegHeader(0xC2, 0x22, 2500, 2450), "image/jpeg", true},
		"progressive JPEG of 30 MB":         {jpegHeader(0xC2, 0x22, 2048, 1536), "image/jpeg", false},
		"baseline JPEG of 49 MB":            {jpegHeader(0xC0, 0x22, 3600, 3600), "image/jpeg", false},
	} {
		_, err := process(tc.data, tc.contentType)
		if refused := err != nil && strings.Contains(err.Error(), "decompression bomb"); refused != tc.tooLarge {
			t.Errorf("%s: error = %v, want refused because of the size: %v", name, err, tc.tooLarge)
		}
	}
}

// waitingFile reports its first read and waits before it gives any data.
type waitingFile struct {
	uploadedFile
	entered chan<- struct{}
	release <-chan struct{}
}

func (f waitingFile) Read(p []byte) (int, error) {
	select {
	case f.entered <- struct{}{}:
	default:
	}
	<-f.release
	return f.uploadedFile.Read(p)
}

// Many uploads at once must not add up to more memory than a small server has.
func TestFewImagesAreProcessedAtOnce(t *testing.T) {
	var picture bytes.Buffer
	if err := jpeg.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 200, 200)), nil); err != nil {
		t.Fatal(err)
	}
	header := &multipart.FileHeader{Header: textproto.MIMEHeader{"Content-Type": {"image/jpeg"}}}
	const uploads = 10
	entered, release, results := make(chan struct{}, uploads), make(chan struct{}), make(chan error, uploads)
	for range uploads {
		go func() {
			_, err := CompressAndResize(waitingFile{uploadedFile{bytes.NewReader(picture.Bytes())}, entered, release}, header)
			results <- err
		}()
	}
	time.Sleep(200 * time.Millisecond)
	if running := len(entered); running < 1 || running > 2 {
		t.Errorf("%d images are processed at once, want 1 or 2", running)
	}
	close(release)
	for range uploads {
		if err := <-results; err != nil {
			t.Errorf("a waiting upload failed: %v", err)
		}
	}
}
