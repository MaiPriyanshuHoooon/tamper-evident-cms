package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// The band that every page of the demo shows. It is added to the demo's own copy of the built pages; the programs
// and the pages of an installation have nothing of it.
const (
	bandWords = "DEMO: made-up officers and cases. Not a real system. Do not enter real case data."
	bandStyle = ".demo-band{position:fixed;left:0;right:0;bottom:0;z-index:1000;padding:6px 12px;background:#ffd60a;" +
		"color:#000;font:700 14px/1.4 system-ui,sans-serif;text-align:center}body{padding-bottom:36px}" +
		"@media(min-width:761px){.menu{padding-bottom:46px!important}}\n" // Settings stands above the band
)

// demoPages copies the built pages of from into the new folder to and adds the band.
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
	text = strings.Replace(text, "</head>", `<link rel="stylesheet" href="/demo-band.css"></head>`, 1)
	text = strings.Replace(text, "</body>", `<div class="demo-band" role="note">`+bandWords+`</div></body>`, 1)
	if err := os.WriteFile(filepath.Join(to, "demo-band.css"), []byte(bandStyle), 0o644); err != nil {
		return err
	}
	return os.WriteFile(index, []byte(text), 0o644)
}
