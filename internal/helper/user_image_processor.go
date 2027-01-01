//go:build cgo

// internal/helper/image_processor.go
package helper

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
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

// CompressAndResize processes uploaded image: validates, resizes, and compresses to WebP
func CompressAndResize(file multipart.File, fileHeader *multipart.FileHeader) ([]byte, error) {
	// Validate image content (deep validation)
	if err := ValidateImageContent(file); err != nil {
		return nil, err
	}

	// Refuse a decompression bomb before the decoder reserves its memory
	declaredWidth, declaredHeight, err := declaredDimensions(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read image dimensions: %w", err)
	}
	if err := ValidateDecompressedSize(declaredWidth, declaredHeight); err != nil {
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

// declaredDimensions reads the width and the height from the header of the image
// without decoding it.
func declaredDimensions(file multipart.File) (width, height int, err error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return 0, 0, err
	}
	config, format, err := image.DecodeConfig(file)
	if err != nil {
		return 0, 0, err
	}
	if format == "ico" {
		return embeddedIconDimensions(file)
	}
	return config.Width, config.Height, nil
}

// embeddedIconDimensions reads the size of the PNG or bitmap inside an ICO file.
// The directory of the file names at most 256 pixels, but the decoder uses the
// size of the embedded image, which can be much larger.
func embeddedIconDimensions(file multipart.File) (width, height int, err error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return 0, 0, err
	}
	directory, err := ico.ParseIco(file)
	if err != nil {
		return 0, 0, err
	}
	icon := directory.FindBestIcon()
	if icon == nil {
		return 0, 0, errors.New("the ICO file holds no image")
	}

	header := make([]byte, 24)
	if _, err := file.ReadAt(header, int64(icon.Offset)); err != nil {
		return 0, 0, err
	}
	if string(header[:8]) == "\x89PNG\r\n\x1a\n" {
		return int(binary.BigEndian.Uint32(header[16:])), int(binary.BigEndian.Uint32(header[20:])), nil
	}
	// The height of a bitmap covers the image and its mask.
	return int(binary.LittleEndian.Uint32(header[4:])), int(binary.LittleEndian.Uint32(header[8:]) / 2), nil
}

// ValidateDecompressedSize prevents decompression bomb attacks
func ValidateDecompressedSize(width, height int) error {
	const maxPixels = MaxDecompressedSize / 4 // RGBA = 4 bytes per pixel

	// The single checks keep the product from an overflow.
	if width > maxPixels || height > maxPixels || width*height > maxPixels {
		return fmt.Errorf("decompression bomb detected: image of %dx%d pixels is too large", width, height)
	}

	return nil
}

// convertToWebPWithSizeLimit converts image to WebP with iterative quality reduction
func convertToWebPWithSizeLimit(img image.Image) ([]byte, error) {
	qualities := []int{85, 75, 60, 50, 40}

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

// decodeImage decodes image from multipart file
func decodeImage(file multipart.File, fileHeader *multipart.FileHeader) (image.Image, error) {
	// Reset file pointer
	if _, err := file.Seek(0, 0); err != nil {
		return nil, err
	}

	// Try to decode based on content type
	contentType := fileHeader.Header.Get("Content-Type")

	switch contentType {
	case "image/jpeg":
		return jpeg.Decode(file)
	case "image/png":
		return png.Decode(file)
	case "image/webp":
		return webp.Decode(file)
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
		img, _, err := image.Decode(file)
		if err != nil {
			return nil, fmt.Errorf("unsupported image format or corrupted file")
		}
		return img, nil
	}
}
