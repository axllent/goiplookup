package main

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"time"

	"github.com/oschwald/geoip2-golang"
)

// UpdateGeoLite2Country updates GeoLite2-Country.mmdb
func updateGeoLite2Country() {

	key := os.Getenv("LICENSEKEY")
	if key == "" && licenseKey != "" {
		key = licenseKey
	}

	if key == "" {
		fmt.Println("Error: GeoIP License Key not set.\nPlease see https://github.com/axllent/goiplookup#database-updates")
		os.Exit(1)
	}

	dbUpdateURL := fmt.Sprintf("https://download.maxmind.com/app/geoip_download?edition_id=GeoLite2-Country&license_key=%s&suffix=tar.gz", key)

	updateRequired, err := requiresDBUpdate(dbUpdateURL)
	if err != nil {
		fmt.Println(err.Error())
		os.Exit(1)
	}

	if !updateRequired {
		verbose("No database update available")
		os.Exit(0)
	}

	verbose("Updating GeoLite2-Country.mmdb")

	// check the output directory is writeable
	if _, err := os.Stat(dataDir); os.IsNotExist(err) {
		if err := os.MkdirAll(dataDir, os.ModePerm); err != nil {
			fmt.Println("Error: Cannot create", dataDir)
			os.Exit(1)
		}
	}

	if _, err := os.Stat(dataDir); err != nil {
		fmt.Println("Error: Cannot create", dataDir)
		os.Exit(1)
	}

	// use a unique, exclusively created temporary file rather than a fixed
	// path in the shared temp directory, which could be pre-created or
	// symlinked by another local user
	tmpFile, err := os.CreateTemp("", "goiplookup-*.tar.gz")
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	gzFile := tmpFile.Name()
	_ = tmpFile.Close()

	if err := downloadToFile(gzFile, dbUpdateURL); err != nil {
		_ = os.Remove(gzFile)
		fmt.Println(err)
		os.Exit(1)
	}

	if err := extractDatabaseFile(dataDir, gzFile); err != nil {
		_ = os.Remove(gzFile)
		fmt.Println(err)
		os.Exit(1)
	}

	if err := os.Remove(gzFile); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// get last-modified header to see if it is an update
func requiresDBUpdate(updateURL string) (bool, error) {
	dstFile := path.Join(dataDir, "GeoLite2-Country.mmdb")
	if !isFile(dstFile) {
		// missing local file, update
		return true, nil
	}

	info, err := os.Stat(dstFile)
	if err != nil {
		return false, err
	}

	lastModifiedLocal := info.ModTime()

	res, err := http.Head(updateURL)
	if err != nil {
		return false, redactURLError(err)
	}
	_ = res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return false, fmt.Errorf("update check failed: %s", res.Status)
	}

	lmHdr := res.Header.Get("last-modified")
	if lmHdr == "" {
		return false, errors.New("update server returned unexpected response")
	}

	lastModifiedRemote, err := time.Parse(time.RFC1123, lmHdr)
	if err != nil {
		return false, err
	}

	return lastModifiedRemote.After(lastModifiedLocal), nil
}

// func getLastModifiedFromHeader(h string) time.Time {
// 	var t time.Time
// 	if h == "" {
// 		return t
// 	}
// 	t, _ = time.Parse(time.RFC1123, h)
// 	return t
// }

// ExtractDatabaseFile extracts just the GeoLite2-Country.mmdb from the tar.gz
func extractDatabaseFile(dst string, tarGz string) error {
	verbose(fmt.Sprintf("Opening %s", tarGz))

	re, _ := regexp.Compile(`GeoLite2\-Country\.mmdb$`)

	r, err := os.Open(tarGz)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()

	gzr, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer func() { _ = gzr.Close() }()

	tr := tar.NewReader(gzr)

	for {
		header, err := tr.Next()

		switch {
		// the archive ended without containing the database
		case err == io.EOF:
			return errors.New("GeoLite2-Country.mmdb not found in downloaded archive")
		// return any other error
		case err != nil:
			return err
		// if the header is nil, just skip it (not sure how this happens)
		case header == nil:
			continue
		}

		// the target location where the dir/file should be created
		target := filepath.Join(dst, header.Name)

		// check the file type
		switch header.Typeflag {

		case tar.TypeReg:

			if re.Match([]byte(target)) {
				return installDatabase(tr, filepath.Join(dst, "GeoLite2-Country.mmdb"))
			}
		}
	}
}

// installDatabase writes the database to a temporary file in the same
// directory as outFile, validates it, then atomically renames it over
// outFile so readers never see a partially written database
func installDatabase(src io.Reader, outFile string) error {
	tmpFile, err := os.CreateTemp(filepath.Dir(outFile), ".GeoLite2-Country.mmdb.*")
	if err != nil {
		return err
	}
	tmpName := tmpFile.Name()
	// no-op once the file has been renamed
	defer func() { _ = os.Remove(tmpName) }()

	verbose(fmt.Sprintf("Copy GeoLite2-Country.mmdb to %s for testing", tmpName))
	if _, err := io.Copy(tmpFile, src); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}

	db, err := geoip2.Open(tmpName)
	if err != nil {
		return errors.New("downloaded GeoLite2-Country.mmdb database corrupt, aborting update")
	}
	_ = db.Close()

	// os.CreateTemp creates files as 0600
	if err := os.Chmod(tmpName, 0644); err != nil {
		return err
	}

	verbose(fmt.Sprintf("Move %s to %s", tmpName, outFile))

	return os.Rename(tmpName, outFile)
}
