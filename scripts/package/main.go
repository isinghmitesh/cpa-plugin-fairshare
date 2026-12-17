// Command package zips a built plugin library the way the CLIProxyAPI plugin
// store expects: the library alone at the root of the archive. It also writes
// <archive>.sha256, one line in the format of checksums.txt.
//
//	go run ./scripts/package -library dist/fairshare.so -archive fairshare_1.0.0_linux_amd64.zip
package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

func main() {
	library := flag.String("library", "", "built plugin library")
	archive := flag.String("archive", "", "zip file to write")
	flag.Parse()
	if *library == "" || *archive == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*library, *archive); err != nil {
		fmt.Fprintln(os.Stderr, "package:", err)
		os.Exit(1)
	}
}

func run(library, archive string) error {
	data, err := os.ReadFile(library)
	if err != nil {
		return err
	}
	out, err := os.Create(archive)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(out)
	header := &zip.FileHeader{Name: filepath.Base(library), Method: zip.Deflate}
	header.SetMode(0o755)
	header.Modified = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	w, err := zw.CreateHeader(header)
	if err == nil {
		_, err = w.Write(data)
	}
	if err == nil {
		err = zw.Close()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}

	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	line := hex.EncodeToString(h.Sum(nil)) + "  " + filepath.Base(archive) + "\n"
	return os.WriteFile(archive+".sha256", []byte(line), 0o644)
}
