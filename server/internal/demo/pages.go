package main

import (
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed" // fill.js
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The band that every page of the demo shows. It is added to the demo's own copy of the built pages; the programs
// and the pages of an installation have nothing of it.
const (
	bandWords = "DEMO: made-up officers and cases. Not a real system. Do not enter real case data."
	bandStyle = ".demo-band{position:fixed;left:0;right:0;bottom:0;z-index:1000;padding:6px 12px;background:#ffd60a;" +
		"color:#000;font:700 14px/1.4 system-ui,sans-serif;text-align:center}body{padding-bottom:36px}" +
		"body:has(#content) .demo-fill{display:inline-block}.demo-fill{display:none;margin:0 10px;padding:3px 12px;border:0;" +
		"border-radius:6px;background:#000;color:#ffd60a;font:inherit;cursor:pointer}.demo-fill:disabled{opacity:.6}" +
		"@media(min-width:761px){.menu{padding-bottom:46px!important}}\n" // Settings stands above the band
)

// fillScript is the button that types made-up details into the page that is open.
//
//go:embed fill.js
var fillScript []byte

const fillButton = `<button type="button" class="demo-fill">Fill with demo details</button><span role="status"></span>`

// demoPages copies the built pages of from into the new folder to and adds the band with its button.
func demoPages(from, to string) error {
	if err := os.CopyFS(to, os.DirFS(from)); err != nil {
		return err
	}
	index := filepath.Join(to, "index.html")
	page, err := os.ReadFile(index)
	if err != nil {
		return err
	}
	text := string(page)
	if strings.Count(text, "</head>") != 1 || strings.Count(text, "</body>") != 1 {
		return errors.New("index.html has no one end of head and of body: the demo's band cannot be added")
	}
	text = strings.Replace(text, "</head>", `<link rel="stylesheet" href="/demo-band.css"><script defer src="/demo-fill.js"></script></head>`, 1)
	text = strings.Replace(text, "</body>", `<div class="demo-band" role="note">`+bandWords+fillButton+`</div></body>`, 1)
	if err := os.WriteFile(filepath.Join(to, "demo-band.css"), []byte(bandStyle), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(to, "demo-fill.js"), fillScript, 0o644); err != nil {
		return err
	}
	return os.WriteFile(index, []byte(text), 0o644)
}

// demoFiles puts the files that a Super Admin chooses in the browser beside the pages: the certificate of a new
// officer and a newer revocation list, each with the certificate of the demo's DSC root.
//
// limit: there is no token for the new officer on the demo's desk, so that officer cannot sign in.
func demoFiles(root authority, to string) error {
	key, err := newKey()
	if err != nil {
		return err
	}
	cert, err := certify(&x509.Certificate{Subject: pkix.Name{CommonName: "Demo New Officer"},
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment}, &root, key.Public(), nil)
	if err != nil {
		return err
	}
	list, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(2),
		ThisUpdate: time.Now(), NextUpdate: time.Now().Add(certified)}, root.cert, root.key)
	if err != nil {
		return err
	}
	ca := pemBlock("CERTIFICATE", root.cert.Raw)
	for name, data := range map[string][]byte{"demo-dsc-root.pem": ca, "demo-list.crl": list,
		"demo-new-officer.pem": append(pemBlock("CERTIFICATE", cert.Raw), ca...)} {
		if err := os.WriteFile(filepath.Join(to, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
