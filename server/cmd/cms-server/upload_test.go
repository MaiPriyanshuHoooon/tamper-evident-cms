package main_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The running program gives the API its storage folder (F5.7, SDS 5.1).
func TestServe_AnOfficerUploadsAFileIntoTheStorageFolder_FR_CASE_02(t *testing.T) {
	s := newSite(t)
	s.appendBlock(t)
	o := s.addOfficer(t, "u-analyst", signs)
	p := s.start(t)
	res := s.signIn(t, o, s.url)
	if res.StatusCode != http.StatusNoContent || len(res.Cookies()) != 1 {
		t.Fatalf("sign-in: %d\n%s", res.StatusCode, p.out)
	}
	cookie := res.Cookies()[0].Name + "=" + res.Cookies()[0].Value
	res, body := s.do(t, "GET", "/api/me", nil, map[string]string{"Cookie": cookie})
	var me struct {
		CSRF string `json:"csrf_token"`
	}
	if res.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &me) != nil || me.CSRF == "" {
		t.Fatalf("me: %d %s", res.StatusCode, body)
	}

	var form bytes.Buffer
	m := multipart.NewWriter(&form)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="a.pdf"`)
	h.Set("Content-Type", "application/pdf")
	part, err := m.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	part.Write([]byte("abc"))
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	res, body = s.do(t, "POST", "/api/files", form.Bytes(), map[string]string{
		"Cookie": cookie, "Origin": s.url, "X-CSRF-Token": me.CSRF, "Content-Type": m.FormDataContentType()})
	var got struct {
		SHA256 string `json:"sha256"`
	}
	// FIPS 180-2 A.1.
	const abc = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if res.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &got) != nil || got.SHA256 != abc {
		t.Fatalf("upload: %d %s\n%s", res.StatusCode, body, p.out)
	}
	found := false
	if err := filepath.WalkDir(s.storage, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, readErr := os.ReadFile(path)
			found = found || readErr == nil && string(b) == "abc"
			return readErr
		}
		return err
	}); err != nil || !found {
		t.Errorf("the file is not in the storage folder: %v", err)
	}
}

// A folder for large files that cannot be written is said at the start, not first when an officer sends a file.
func TestServe_WarnsAtTheStartOfAnUploadFolderThatCannotBeWritten(t *testing.T) {
	for folder, warnings := range map[string]int{"/proc/sys": 1, t.TempDir(): 0} { // nobody can write into /proc/sys
		s := newSite(t)
		s.config["upload_folder"] = folder
		p := s.start(t)
		p.signal(t)
		p.wantStopped(t, 20*time.Second)
		if got := p.out.lines("upload_folder cannot be made or written"); got != warnings {
			t.Errorf("%s: %d warnings, want %d\n%s", folder, got, warnings, p.out)
		}
		if left, err := os.ReadDir(folder); warnings == 0 && (err != nil || len(left) != 0) {
			t.Errorf("left in the folder: %v %v", left, err)
		}
	}
}
