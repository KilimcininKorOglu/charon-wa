package helper

import (
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.mau.fi/whatsmeow"
)

const (
	movHeader = "\x00\x00\x00\x14ftypqt  \x00\x00\x02\x00qt  "
	aviHeader = "RIFF\x00\x10\x00\x00AVI LIST"
	mkvHeader = "\x1A\x45\xDF\xA3\x93\x42\x82\x88matroska"
	bmpHeader = "BM\x46\x00\x00\x00\x00\x00\x00\x00\x36\x00"
	icoHeader = "\x00\x00\x01\x00\x01\x00\x10\x10"
)

// The recipient's app chooses how it opens a file by this type. It must fit the data,
// also when the name says nothing or something else.
func TestMessageHasTheTypeOfItsFile(t *testing.T) {
	for name, tc := range map[string]struct{ mediaType, filename, data, want string }{
		"MOV":                {"video", "clip.mov", movHeader, "video/quicktime"},
		"MOV without a name": {"video", "clip", movHeader, "video/quicktime"},
		"AVI":                {"video", "clip.avi", aviHeader, "video/x-msvideo"},
		"MKV":                {"video", "clip.mkv", mkvHeader, "video/x-matroska"},
		"WebM":               {"video", "clip.webm", "\x1A\x45\xDF\xA3\x93\x42\x82\x84webm", "video/webm"},
		"MP4":                {"video", "clip.mp4", "\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom", "video/mp4"},
		"PNG without a name": {"image", "photo", "\x89PNG\x0D\x0A\x1A\x0A", "image/png"},
		"PNG named as JPEG":  {"image", "photo.jpg", "\x89PNG\x0D\x0A\x1A\x0A", "image/png"},
		"BMP":                {"document", "scan.bmp", bmpHeader, "image/bmp"},
		"ICO":                {"document", "icon", icoHeader, "image/x-icon"},
		"Office file":        {"document", "a.docx", "PK\x03\x04", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		"unknown data":       {"document", "a.xyz", "PK\x03\x04", "application/octet-stream"},
	} {
		messages := CreateMediaMessages(whatsmeow.UploadResponse{}, []byte(tc.data), "", tc.filename, tc.mediaType)
		got := messages[0].GetVideoMessage().GetMimetype() + messages[0].GetImageMessage().GetMimetype() + messages[0].GetDocumentMessage().GetMimetype()
		if got != tc.want {
			t.Errorf("%s: MIME type = %q, want %q", name, got, tc.want)
		}
	}
}

// WhatsApp shows a player only for a message of the type audio. The samples are
// the first bytes that the format specifications define.
func TestMediaTypeFollowsTheContent(t *testing.T) {
	for name, tc := range map[string]struct{ data, want string }{
		"OGG":                      {"OggS\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00", "audio"},
		"MP3 without an ID3 tag":   {"\xFF\xFB\x90\x64\x00\x00\x00\x00", "audio"},
		"MP3 with an ID3 tag":      {"ID3\x04\x00\x00\x00\x00\x00\x00", "audio"},
		"M4A":                      {"\x00\x00\x00\x20ftypM4A \x00\x00\x00\x00M4A mp42isom\x00\x00\x00\x00", "audio"},
		"MP4 video":                {"\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom", "video"},
		"MOV video":                {movHeader, "video"},
		"AVI video":                {aviHeader, "video"},
		"MKV video":                {mkvHeader, "video"},
		"BMP":                      {bmpHeader, "document"}, // WhatsApp does not show these two
		"ICO":                      {icoHeader, "document"},
		"PNG":                      {"\x89PNG\x0D\x0A\x1A\x0A", "image"},
		"JPEG":                     {"\xFF\xD8\xFF\xE0", "image"},
		"PDF":                      {"%PDF-1.7", "document"},
		"UTF-16 text":              {"\xFF\xFEh\x00i\x00", "document"},
		"invalid MPEG bit rate":    {"\xFF\xFB\xF0\x64", "document"},
		"too short for any format": {"\xFF\xFB", "document"},
		"empty":                    {"", "document"},
	} {
		if got := DetectMediaTypeFromBytes([]byte(tc.data)); got != tc.want {
			t.Errorf("%s: type = %q, want %q", name, got, tc.want)
		}
	}
}

// The MIME types are the registered ones of IANA. WhatsApp needs the codec of
// an OGG file.
func TestMimeTypeFollowsTheExtension(t *testing.T) {
	const office = "application/vnd.openxmlformats-officedocument."
	for filename, tc := range map[string]struct{ mediaType, want string }{
		"voice.ogg":   {"audio", "audio/ogg; codecs=opus"},
		"song.MP3":    {"audio", "audio/mpeg"},
		"memo.m4a":    {"audio", "audio/mp4"},
		"letter.doc":  {"document", "application/msword"},
		"letter.docx": {"document", office + "wordprocessingml.document"},
		"sheet.xlsx":  {"document", office + "spreadsheetml.sheet"},
		"slides.pptx": {"document", office + "presentationml.presentation"},
		"unknown.xyz": {"document", "application/octet-stream"},
	} {
		if got := GetMimeType(tc.mediaType, filename, nil); got != tc.want {
			t.Errorf("%s: MIME type = %q, want %q", filename, got, tc.want)
		}
	}
}

// The recipient sees the name, and its extension decides how WhatsApp shows the
// file. RFC 6266 defines the header, and filename* wins over filename.
func TestDownloadedFileHasACleanNameAndAKnownType(t *testing.T) {
	const base, pdf = "https://example.com", "%PDF-1.7"
	for name, tc := range map[string]struct{ disposition, url, contentType, data, want string }{
		"both parameters":         {`attachment; filename="report.pdf"; filename*=UTF-8''report.pdf`, "/x", "", pdf, "report.pdf"},
		"encoded name":            {`attachment; filename="a.pdf"; filename*=UTF-8''%C5%9Fema.pdf`, "/x", "", pdf, "şema.pdf"},
		"parameter after it":      {`attachment; filename="report.pdf"; size=10`, "/x", "", pdf, "report.pdf"},
		"spaces without quotes":   {`attachment; filename=my report.pdf; size=10`, "/x", "", pdf, "my report.pdf"},
		"path in the name":        {`attachment; filename="../../etc/report.pdf"`, "/x", "", pdf, "report.pdf"},
		"no name in the header":   {`inline`, "/files/report.pdf", "", pdf, "report.pdf"},
		"slash in the query":      {"", "/files/report.pdf?sig=ab/cd", "", pdf, "report.pdf"},
		"encoded URL":             {"", "/files/my%20report.pdf", "", pdf, "my report.pdf"},
		"type from the header":    {"", "/invoices/42/download", "application/pdf; charset=binary", "x", "download.pdf"},
		"type from the content":   {"", "/invoices/42/download", "application/octet-stream", pdf, "download.pdf"},
		"image without extension": {"", "/avatar", "", "\x89PNG\x0D\x0A\x1A\x0A", "avatar.png"},
		"video without extension": {"", "/clip", "", movHeader, "clip.mov"},
		"extension of its own":    {"", "/data.json", "", `{"a":1}`, "data.json"},
		"no path":                 {"", "/", "application/pdf", pdf, "document.pdf"},
		"nothing known":           {"", "", "", "\x00\x01\x02", "document.bin"},
	} {
		resp := &http.Response{Header: http.Header{"Content-Disposition": {tc.disposition}, "Content-Type": {tc.contentType}}}
		if got := downloadFilename(resp, base+tc.url, []byte(tc.data)); got != tc.want {
			t.Errorf("%s: name = %q, want %q", name, got, tc.want)
		}
	}
}

// The recipient must get the bytes of the file, also from a server that
// compresses its answers.
func TestDownloadReturnsTheUncompressedFile(t *testing.T) {
	const file = "%PDF-1.7 synthetic"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			t.Error("the request does not accept gzip, so the test covers nothing")
		}
		w.Header().Set("Content-Encoding", "gzip")
		compressed := gzip.NewWriter(w)
		if _, err := compressed.Write([]byte(file)); err != nil {
			t.Errorf("write: %v", err)
		}
		if err := compressed.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	req, err := newDownloadRequest(t.Context(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	// The real client refuses the loopback address of the test server.
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	reservation := ReserveMedia(1)
	t.Cleanup(reservation.Release)
	data, err := readDownloadBody(resp, maxDownloadSize, reservation)
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if string(data) != file {
		t.Errorf("downloaded %q, want %q", data, file)
	}
}
