package helper

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
)

// maxDownloadSize mirrors WhatsApp's ~100MB document limit.
const maxDownloadSize = 100 * 1024 * 1024

// DetectMediaType detects media type from filename extension
func DetectMediaType(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))

	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		return "image"
	case ".mp4", ".mov", ".avi", ".mkv":
		return "video"
	case ".mp3", ".ogg", ".m4a", ".opus":
		return "audio"
	case ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".txt", ".zip":
		return "document"
	default:
		return "document"
	}
}

// DetectMediaTypeFromBytes returns the high-level media category inferred from
// content sniffing (http.DetectContentType over the first 512 bytes). Callers
// should use this as the authoritative category instead of the client-supplied
// filename extension.
func DetectMediaTypeFromBytes(data []byte) string {
	sniffed := http.DetectContentType(data)
	switch {
	case sniffed == "application/ogg", isMP3Frame(data), isM4A(data):
		return "audio" // http.DetectContentType does not report these as audio
	case strings.HasPrefix(sniffed, "image/"):
		return "image"
	case strings.HasPrefix(sniffed, "video/"):
		return "video"
	case strings.HasPrefix(sniffed, "audio/"):
		return "audio"
	default:
		return "document"
	}
}

// isMP3Frame reports whether the data starts with the header of an MPEG Layer III
// frame. An MP3 file without an ID3 tag starts this way. The check of the layer
// keeps out UTF-16 text, whose byte order mark looks like a frame header.
func isMP3Frame(data []byte) bool {
	return len(data) >= 4 &&
		data[0] == 0xFF && data[1]&0xE0 == 0xE0 && // frame sync
		data[1]&0x06 == 0x02 && // Layer III
		data[2]&0xF0 != 0xF0 && data[2]&0x0C != 0x0C // valid bit rate and sample rate
}

// isM4A reports an MPEG-4 file with audio only.
func isM4A(data []byte) bool {
	return len(data) >= 11 && string(data[4:11]) == "ftypM4A"
}

// audioMimeTypes maps an audio extension to its MIME type. WhatsApp plays an OGG
// file only when it holds Opus.
var audioMimeTypes = map[string]string{
	".mp3":  "audio/mpeg",
	".m4a":  "audio/mp4",
	".ogg":  "audio/ogg; codecs=opus",
	".opus": "audio/ogg; codecs=opus",
}

// imageMimeTypes maps an image extension to its MIME type.
var imageMimeTypes = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
}

// documentMimeTypes maps a document extension to its MIME type.
var documentMimeTypes = map[string]string{
	".pdf":  "application/pdf",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls":  "application/vnd.ms-excel",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".ppt":  "application/vnd.ms-powerpoint",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".txt":  "text/plain",
	".csv":  "text/csv",
	".zip":  "application/zip",
}

// lookupMimeType returns the mapped MIME type, or fallback for an unknown
// extension.
func lookupMimeType(table map[string]string, ext, fallback string) string {
	if mime, ok := table[ext]; ok {
		return mime
	}
	return fallback
}

// GetMimeType returns MIME type based on media type
func GetMimeType(mediaType, filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))

	switch mediaType {
	case "image":
		return lookupMimeType(imageMimeTypes, ext, "image/jpeg")
	case "video":
		return "video/mp4"
	case "audio":
		return lookupMimeType(audioMimeTypes, ext, "audio/mpeg")
	default: // document
		return lookupMimeType(documentMimeTypes, ext, "application/octet-stream")
	}
}

// CreateMediaMessage creates WhatsApp media message based on type
func CreateMediaMessage(uploaded whatsmeow.UploadResponse, caption, filename, mediaType string) *waE2E.Message {
	msg := &waE2E.Message{}
	mimeType := GetMimeType(mediaType, filename)

	switch mediaType {
	case "image":
		msg.ImageMessage = &waE2E.ImageMessage{
			Caption:       &caption,
			URL:           &uploaded.URL,
			DirectPath:    &uploaded.DirectPath,
			MediaKey:      uploaded.MediaKey,
			Mimetype:      &mimeType,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    &uploaded.FileLength,
		}
	case "video":
		msg.VideoMessage = &waE2E.VideoMessage{
			Caption:       &caption,
			URL:           &uploaded.URL,
			DirectPath:    &uploaded.DirectPath,
			MediaKey:      uploaded.MediaKey,
			Mimetype:      &mimeType,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    &uploaded.FileLength,
		}
	case "audio":
		msg.AudioMessage = &waE2E.AudioMessage{
			URL:           &uploaded.URL,
			DirectPath:    &uploaded.DirectPath,
			MediaKey:      uploaded.MediaKey,
			Mimetype:      &mimeType,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    &uploaded.FileLength,
		}
	default: // document
		msg.DocumentMessage = &waE2E.DocumentMessage{
			Caption:       &caption,
			URL:           &uploaded.URL,
			DirectPath:    &uploaded.DirectPath,
			MediaKey:      uploaded.MediaKey,
			Mimetype:      &mimeType,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    &uploaded.FileLength,
			FileName:      &filename,
		}
	}

	return msg
}

// CreateMediaMessages returns the messages that carry a file and its text.
// WhatsApp has no caption on audio, so the text follows as a message of its own.
func CreateMediaMessages(uploaded whatsmeow.UploadResponse, caption, filename, mediaType string) []*waE2E.Message {
	messages := []*waE2E.Message{CreateMediaMessage(uploaded, caption, filename, mediaType)}
	if mediaType == "audio" && strings.TrimSpace(caption) != "" {
		messages = append(messages, &waE2E.Message{Conversation: &caption})
	}
	return messages
}

// mediaDownloadClient is a package-level SSRF-safe HTTP client reused across
// all download calls. Sharing the client keeps TCP/TLS connection pools warm
// and avoids per-request Transport allocations.
var mediaDownloadClient = &http.Client{
	Timeout:   30 * time.Second,
	Transport: NewExternalTransport(),
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		if err := ValidateExternalURL(req.URL.String()); err != nil {
			return fmt.Errorf("redirect to blocked URL: %v", err)
		}
		return nil
	},
}

// newDownloadRequest builds the GET request used for external media downloads.
// The browser-like headers exist because several CDNs answer 403 without them.
func newDownloadRequest(ctx context.Context, url string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %v", err)
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/119.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "application/pdf,image/*,video/*,audio/*,*/*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Connection", "keep-alive")
	// Only the origin: the client repeats the header to the host behind a redirect, and
	// the rest of the URL can hold a password or a token.
	req.Header.Set("Referer", req.URL.Scheme+"://"+req.URL.Host+"/")
	// Do not set Accept-Encoding: the client decompresses an answer only when it
	// asked for the compression itself.
	return req, nil
}

// ErrFileTooLarge reports a remote file above the limit of its media type.
var ErrFileTooLarge = errors.New("file too large")

// MediaURLError reports a URL that gives no file. Reason is a sentence for the client
// without internal details.
type MediaURLError struct {
	Reason string
	Err    error
}

func (e *MediaURLError) Error() string {
	return fmt.Sprintf("%s: %v", e.Reason, e.Err)
}

func (e *MediaURLError) Unwrap() error { return e.Err }

// readDownloadBody streams the response body with a hard size ceiling. It never
// buffers more than limit+1 bytes of an untrusted response. The length in the
// header says nothing about a compressed answer.
func readDownloadBody(resp *http.Response, limit int64, reservation *MediaReservation) ([]byte, error) {
	if resp.ContentLength > limit {
		return nil, fmt.Errorf("%w: %d bytes (max %d)", ErrFileTooLarge, resp.ContentLength, limit)
	}

	buf := &bytes.Buffer{}
	n, err := io.Copy(buf, io.LimitReader(reservingReader{resp.Body, reservation}, limit+1))
	if errors.Is(err, ErrMediaBusy) {
		return nil, err
	}
	if err != nil {
		return nil, &MediaURLError{"The server of the media URL did not send the whole file", err}
	}
	if n > limit {
		return nil, fmt.Errorf("%w: exceeds %d bytes", ErrFileTooLarge, limit)
	}
	if n == 0 {
		return nil, &MediaURLError{"The file at the media URL is empty", io.ErrUnexpectedEOF}
	}
	return buf.Bytes(), nil
}

// filenameFromContentDisposition extracts the file name, or "" when the header
// carries none. Some servers send a name with spaces and without quotes, which
// the parser refuses, so such a name is cut out up to the next parameter.
func filenameFromContentDisposition(header string) string {
	_, params, err := mime.ParseMediaType(header)
	filename := params["filename"]
	if err != nil {
		_, after, _ := strings.Cut(header, "filename=")
		after, _, _ = strings.Cut(after, ";")
		filename = strings.Trim(after, "\" ")
	}
	// The name can hold a path of the remote server.
	return filename[strings.LastIndexAny(filename, `/\`)+1:]
}

// filenameFromURL returns the last part of the path, or "" when there is none.
func filenameFromURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.Trim(path.Base(parsed.Path), "./")
}

// declaredFilename returns the name that is known before the file arrives.
func declaredFilename(resp *http.Response, rawURL string) string {
	return cmp.Or(filenameFromContentDisposition(resp.Header.Get("Content-Disposition")), filenameFromURL(rawURL))
}

// downloadFilename resolves the name from the Content-Disposition header, then
// from the URL. The extension decides the type of the message, so a name without
// a known one gets the extension of the content.
func downloadFilename(resp *http.Response, rawURL string, data []byte) string {
	filename := declaredFilename(resp, rawURL)
	if isKnownExtension(filepath.Ext(filename)) {
		return filename
	}

	ext := contentExtension(resp.Header.Get("Content-Type"), data)
	if filename == "" {
		return "document" + cmp.Or(ext, ".bin")
	}
	// A JSON or an XLSM file is also text or ZIP, so these two say nothing new
	// about a file that has an extension of its own.
	if filepath.Ext(filename) != "" && (ext == ".txt" || ext == ".zip") {
		return filename
	}
	return filename + ext
}

// isKnownExtension reports whether the extension selects a media or MIME type.
func isKnownExtension(ext string) bool {
	_, document := documentMimeTypes[strings.ToLower(ext)]
	return document || DetectMediaType(ext) != "document"
}

// DownloadFile downloads file from URL and returns data and filename. maxSize gives
// the limit for a file name. The file counts toward the reservation, and the download
// ends with ctx. The error is a *MediaURLError when another URL can succeed.
func DownloadFile(ctx context.Context, url string, maxSize func(filename string) int, reservation *MediaReservation) ([]byte, string, error) {
	// Validate URL to prevent SSRF attacks
	if err := ValidateExternalURL(url); err != nil {
		return nil, "", &MediaURLError{"The media URL is not allowed. Use a public http or https address", err}
	}

	req, err := newDownloadRequest(ctx, url)
	if err != nil {
		return nil, "", err
	}

	resp, err := mediaDownloadClient.Do(req)
	if err != nil {
		return nil, "", &MediaURLError{"The server of the media URL could not be reached", err}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != 200 {
		return nil, "", &MediaURLError{fmt.Sprintf("The server of the media URL answered with the status %d", resp.StatusCode), errors.New(resp.Status)}
	}

	limit := min(int64(maxSize(declaredFilename(resp, url))), maxDownloadSize)
	data, err := readDownloadBody(resp, limit, reservation)
	if err != nil {
		return nil, "", err
	}

	return data, downloadFilename(resp, url, data), nil
}

// contentTypeExtensions maps a content type to the extension of its files.
var contentTypeExtensions = map[string]string{
	"image/jpeg":               ".jpg",
	"image/jpg":                ".jpg",
	"image/png":                ".png",
	"image/gif":                ".gif",
	"image/webp":               ".webp",
	"video/mp4":                ".mp4",
	"audio/mpeg":               ".mp3",
	"audio/mp4":                ".m4a",
	"audio/ogg":                ".ogg",
	"application/ogg":          ".ogg",
	"application/pdf":          ".pdf",
	"application/msword":       ".doc",
	"application/vnd.ms-excel": ".xls",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document":   ".docx",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         ".xlsx",
	"application/vnd.ms-powerpoint":                                             ".ppt",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": ".pptx",
	"text/plain":      ".txt",
	"text/csv":        ".csv",
	"application/zip": ".zip",
}

// contentExtension returns the extension for the declared content type, or else
// for the content itself. It is "" when neither is known.
func contentExtension(contentType string, data []byte) string {
	if isMP3Frame(data) {
		return ".mp3"
	}
	if isM4A(data) {
		return ".m4a"
	}
	for _, candidate := range []string{contentType, http.DetectContentType(data)} {
		mediaType, _, _ := strings.Cut(strings.ToLower(candidate), ";")
		if ext := contentTypeExtensions[strings.TrimSpace(mediaType)]; ext != "" {
			return ext
		}
	}
	return ""
}
