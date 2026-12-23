package api

import "testing"

// A file that was uploaded through the signing program has no type of its own (found in the real run: every report
// reached the reviewer as a .bin file).
func TestKindOfFile_KnownByItsFirstBytes_FR_AUD_12(t *testing.T) {
	for _, c := range []struct{ declared, head, ext string }{
		{"application/octet-stream", "%PDF-1.4\n", ".pdf"},
		{"application/pdf", "text", ".pdf"},
		{"application/octet-stream", "\x89PNG\r\n\x1a\n", ".png"},
		{"application/octet-stream", "\xff\xd8\xff\xe0", ".jpg"},
		{"application/octet-stream", "<html><script>", ".bin"},
		{"text/html", "<html>", ".bin"},
		{"application/octet-stream", "", ".bin"},
	} {
		if mediaType, ext := kindOfFile(c.declared, []byte(c.head)); ext != c.ext || (ext == ".bin") != (mediaType == "application/octet-stream") {
			t.Errorf("%s %q: %s %s, want %s", c.declared, c.head, mediaType, ext, c.ext)
		}
	}
}
