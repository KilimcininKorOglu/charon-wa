package helper

import (
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// WhatsApp shows a player only for a message of the type audio. The samples are
// the first bytes that the format specifications define.
func TestMediaTypeFollowsTheContent(t *testing.T) {
	for name, tc := range map[string]struct{ data, want string }{
		"OGG":                      {"OggS\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00", "audio"},
		"MP3 without an ID3 tag":   {"\xFF\xFB\x90\x64\x00\x00\x00\x00", "audio"},
		"MP3 with an ID3 tag":      {"ID3\x04\x00\x00\x00\x00\x00\x00", "audio"},
		"M4A":                      {"\x00\x00\x00\x20ftypM4A \x00\x00\x00\x00M4A mp42isom\x00\x00\x00\x00", "audio"},
		"MP4 video":                {"\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom", "video"},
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
		if got := GetMimeType(tc.mediaType, filename); got != tc.want {
			t.Errorf("%s: MIME type = %q, want %q", filename, got, tc.want)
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

	req, err := newDownloadRequest(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	// The real client refuses the loopback address of the test server.
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, err := readDownloadBody(resp)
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
