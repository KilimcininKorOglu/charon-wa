//go:build cgo

// internal/helper/image_processor.go
package helper

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // registers the decoder
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/disintegration/imaging"
	"github.com/mat/besticon/ico"
	"github.com/vegidio/webp-go"
)

const (
	MaxAvatarDimension    = 1024
	MinAvatarDimension    = 100
	TargetFileSizeKB      = 500
	TargetFileSizeBytes   = TargetFileSizeKB * 1024
	MaxDecompressedSizeMB = 50
	MaxDecompressedSize   = MaxDecompressedSizeMB * 1024 * 1024
)

// imageSlots limits the images in memory at the same time. Each can need up to
// MaxDecompressedSizeMB, so many parallel uploads could end a small server.
var imageSlots = make(chan struct{}, 2)

// CompressAndResize processes uploaded image: validates, resizes, and compresses to WebP
func CompressAndResize(file multipart.File, fileHeader *multipart.FileHeader) ([]byte, error) {
	imageSlots <- struct{}{}
	defer func() { <-imageSlots }()

	// Validate image content (deep validation)
	if err := ValidateImageContent(file); err != nil {
		return nil, err
	}

	// Refuse a decompression bomb before the decoder reserves its memory
	declared, err := readDeclaredSize(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read image dimensions: %w", err)
	}
	if err := declared.validate(); err != nil {
		return nil, err
	}

	// Decode image
	img, err := decodeImage(file, fileHeader)
	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %w", err)
	}

	// Validate dimensions
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	if width < MinAvatarDimension || height < MinAvatarDimension {
		return nil, fmt.Errorf("image too small: minimum %dx%d pixels", MinAvatarDimension, MinAvatarDimension)
	}

	// Resize if needed (maintain aspect ratio)
	if width > MaxAvatarDimension || height > MaxAvatarDimension {
		img = imaging.Fit(img, MaxAvatarDimension, MaxAvatarDimension, imaging.Lanczos)
	}

	// Convert to WebP with iterative quality reduction to meet size target
	webpData, err := convertToWebPWithSizeLimit(img)
	if err != nil {
		return nil, err
	}

	return webpData, nil
}

// ValidateImageContent performs deep validation on image file
func ValidateImageContent(file multipart.File) error {
	// Read file content for malicious pattern detection
	buffer := make([]byte, 8192) // Read first 8KB
	n, err := file.Read(buffer)
	if err != nil && err != io.EOF {
		return fmt.Errorf("failed to read file: %w", err)
	}

	// Reset file pointer
	if _, err := file.Seek(0, 0); err != nil {
		return fmt.Errorf("failed to reset file pointer: %w", err)
	}

	// Detect malicious content
	if DetectMaliciousContent(buffer[:n]) {
		return errors.New("malicious content detected in file")
	}

	return nil
}

// DetectMaliciousContent scans for embedded scripts or malicious patterns
func DetectMaliciousContent(data []byte) bool {
	content := strings.ToLower(string(data))

	maliciousPatterns := []string{
		"<?php",
		"<script",
		"eval(",
		"base64_decode",
		"system(",
		"exec(",
		"shell_exec",
		"passthru",
		"<iframe",
		"javascript:",
		"onerror=",
		"onload=",
	}

	for _, pattern := range maliciousPatterns {
		if strings.Contains(content, pattern) {
			return true
		}
	}

	return false
}

// declaredSize is the size that the header of an image names, and the memory that
// its decoder needs for each pixel.
type declaredSize struct{ width, height, bytesPerPixel int }

// rgbaBytes is the memory of a pixel in the common formats.
const rgbaBytes = 4

// pngHeaderSize covers the signature of a PNG, the size and the bits per channel.
const pngHeaderSize = 25

// readDeclaredSize reads the size from the header of the image without decoding it.
func readDeclaredSize(file multipart.File) (declaredSize, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return declaredSize{}, err
	}
	config, format, err := image.DecodeConfig(file)
	if err != nil {
		return declaredSize{}, err
	}
	switch format {
	case "ico":
		return embeddedIconSize(file)
	case "png":
		header := make([]byte, pngHeaderSize)
		if _, err := file.ReadAt(header, 0); err != nil {
			return declaredSize{}, err
		}
		return pngSize(header), nil
	case "jpeg":
		coefficients, err := jpegCoefficientBytes(file)
		return declaredSize{config.Width, config.Height, rgbaBytes + coefficients}, err
	}
	return declaredSize{config.Width, config.Height, rgbaBytes}, nil
}

// pngSize reads the size from the first bytes of a PNG. With 16 bits per channel
// a pixel needs twice the memory.
func pngSize(header []byte) declaredSize {
	size := declaredSize{int(binary.BigEndian.Uint32(header[16:])), int(binary.BigEndian.Uint32(header[20:])), rgbaBytes}
	if header[24] == 16 {
		size.bytesPerPixel = 2 * rgbaBytes
	}
	return size
}

// jpegCoefficientBytes returns the memory per pixel that the decoder needs for a
// progressive JPEG in addition to the image: it keeps an int32 for each sample
// until the last scan. The result is 0 for every other JPEG.
//
// The function looks at every possible frame header and takes the largest value,
// because the decoder skips bytes between the segments. A search that follows the
// segments could then miss the header that the decoder uses.
func jpegCoefficientBytes(file multipart.File) (int, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	// ValidateImageFile limited the size of the file.
	data, err := io.ReadAll(file)
	if err != nil {
		return 0, err
	}
	most := 0
	for {
		start := bytes.Index(data, []byte{0xFF, 0xC2})
		if start < 0 {
			return most, nil
		}
		data = data[start+2:]
		most = max(most, frameCoefficientBytes(data))
	}
}

// frameCoefficientBytes reads the sampling factors after the marker of a frame:
// length (2 bytes), precision (1), height (2), width (2), number of components
// (1), and for each component its ID, its factors and its table.
func frameCoefficientBytes(frame []byte) int {
	if len(frame) < 8 {
		return 0
	}
	components := int(frame[7])
	if components < 1 || components > 4 || len(frame) < 8+3*components {
		return 0
	}
	samples, horizontal, vertical := 0, 1, 1
	for i := range components {
		factors := int(frame[8+3*i+1])
		h, v := factors>>4, factors&15
		samples += h * v
		horizontal, vertical = max(horizontal, h), max(vertical, v)
	}
	block := horizontal * vertical
	return (4*samples + block - 1) / block
}

// embeddedIconSize reads the size of the PNG or bitmap inside an ICO file. The
// directory of the file names at most 256 pixels, but the decoder uses the size
// of the embedded image, which can be much larger.
func embeddedIconSize(file multipart.File) (declaredSize, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return declaredSize{}, err
	}
	directory, err := ico.ParseIco(file)
	if err != nil {
		return declaredSize{}, err
	}
	icon := directory.FindBestIcon()
	if icon == nil {
		return declaredSize{}, errors.New("the ICO file holds no image")
	}

	header := make([]byte, pngHeaderSize)
	if _, err := file.ReadAt(header, int64(icon.Offset)); err != nil {
		return declaredSize{}, err
	}
	if string(header[:8]) == "\x89PNG\r\n\x1a\n" {
		return pngSize(header), nil
	}
	// The height of a bitmap covers the image and its mask.
	return declaredSize{int(binary.LittleEndian.Uint32(header[4:])), int(binary.LittleEndian.Uint32(header[8:]) / 2), rgbaBytes}, nil
}

// validate refuses an image that needs more than MaxDecompressedSize when it is
// decoded (a decompression bomb).
func (s declaredSize) validate() error {
	maxPixels := MaxDecompressedSize / s.bytesPerPixel

	// The single checks keep the product from an overflow.
	if s.width > maxPixels || s.height > maxPixels || s.width*s.height > maxPixels {
		return fmt.Errorf("decompression bomb detected: image of %dx%d pixels is too large", s.width, s.height)
	}

	return nil
}

// convertToWebPWithSizeLimit converts image to WebP with iterative quality reduction
func convertToWebPWithSizeLimit(img image.Image) ([]byte, error) {
	qualities := []int{85, 75, 60, 50, 40}

	// libwebp wants colors that are not multiplied with the alpha value, but webp-go
	// passes on the multiplied ones of an image.RGBA, which are darker. It copies the
	// bytes of an image.RGBA as they are, so this one holds the colors for libwebp.
	straight := imaging.Clone(img)
	img = &image.RGBA{Pix: straight.Pix, Stride: straight.Stride, Rect: straight.Rect}

	for _, quality := range qualities {
		var buf bytes.Buffer

		// Encode to WebP
		if err := webp.Encode(&buf, img, &webp.Options{
			Quality: quality,
		}); err != nil {
			return nil, fmt.Errorf("failed to encode WebP: %w", err)
		}

		// Check size
		if buf.Len() <= TargetFileSizeBytes {
			return buf.Bytes(), nil
		}
	}

	// If still too large after quality 40, return error
	return nil, fmt.Errorf("unable to compress image to %dKB", TargetFileSizeKB)
}

// isWebP reads the signature of the file.
func isWebP(file multipart.File) (bool, error) {
	signature := make([]byte, 16)
	n, err := file.ReadAt(signature, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	return http.DetectContentType(signature[:n]) == "image/webp", nil
}

// decodeWebP corrects the type of the image: webp-go returns an image.RGBA whose colors
// are not multiplied with the alpha value.
func decodeWebP(file multipart.File) (image.Image, error) {
	img, err := webp.Decode(file)
	if err != nil {
		return nil, err
	}
	if decoded, ok := img.(*image.RGBA); ok {
		return &image.NRGBA{Pix: decoded.Pix, Stride: decoded.Stride, Rect: decoded.Rect}, nil
	}
	return img, nil
}

// decodeImage decodes image from multipart file
func decodeImage(file multipart.File, fileHeader *multipart.FileHeader) (image.Image, error) {
	// Reset file pointer
	if _, err := file.Seek(0, 0); err != nil {
		return nil, err
	}
	webpFile, err := isWebP(file)
	if err != nil {
		return nil, err
	}
	if webpFile {
		return decodeWebP(file)
	}

	// Try to decode based on content type
	contentType := fileHeader.Header.Get("Content-Type")

	switch contentType {
	case "image/jpeg":
		// A phone stores a turned photo as it is and notes the turn in the EXIF data,
		// which the WebP file does not keep.
		return imaging.Decode(file, imaging.AutoOrientation(true))
	case "image/png":
		return png.Decode(file)
	case "image/x-icon", "image/vnd.microsoft.icon":
		// Fallback for ICO if direct decode fails, standard image.Decode will handle it
		// now that the driver is registered
		img, _, err := image.Decode(file)
		if err != nil {
			return nil, fmt.Errorf("failed to decode ICO file: %w", err)
		}
		return img, nil
	default:
		// Fallback: try generic decode
		img, err := imaging.Decode(file, imaging.AutoOrientation(true))
		if err != nil {
			return nil, fmt.Errorf("unsupported image format or corrupted file")
		}
		return img, nil
	}
}
