package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"

	"github.com/oschwald/geoip2-golang"
)

// LookupAddr looks up an ip or hostname
func lookupAddr(lookup string) {

	var ciso string
	var cname string
	var mmdb string
	var output []string
	var response string
	var ipraw string

	// convert to ip if hostname
	addresses, err := net.LookupHost(lookup)

	if len(addresses) > 0 {
		verbose(fmt.Sprintf("Ip search for: %s", addresses[0]))
		ipraw = addresses[0]
	} else {
		fmt.Println("Error:", err)
		os.Exit(1)
	}

	fi, err := os.Stat(dataDir)
	if err != nil {
		fmt.Println("Error: Directory does not exist", dataDir)
		os.Exit(1)
	}

	switch mode := fi.Mode(); {
	case mode.IsDir(): // if dataDir is dir, append GeoLite2-Country.mmdb
		mmdb = path.Join(dataDir, "GeoLite2-Country.mmdb")
	case mode.IsRegular():
		mmdb = dataDir
	}

	verbose(fmt.Sprintf("Opening %s", mmdb))

	db, err := geoip2.Open(mmdb)
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()

	ip := net.ParseIP(ipraw)

	record, err := db.Country(ip)
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}

	if record.Traits.IsAnonymousProxy {
		verbose("Anonymous IP detected")
		ciso = "A1"
		cname = "Anonymous Proxy"
	} else {
		ciso = record.Country.IsoCode
		cname = record.Country.Names["en"]
	}

	if country || iso {
		if iso && ciso != "" {
			output = append(output, ciso)
		}
		if country && cname != "" {
			output = append(output, cname)
		}
		response = strings.Join(output, ", ")
	} else {
		if ciso == "" {
			response = "GeoIP Country Edition: IP Address not found"
		} else {
			response = fmt.Sprintf("GeoIP Country Edition: %s, %s", ciso, cname)
		}
	}

	fmt.Println(response)
}

// DownloadToFile downloads a URL to a file
func downloadToFile(filepath string, uri string) error {
	verbose(fmt.Sprintf("Downloading %s", redactLicenseKey(uri)))

	// Get the data
	resp, err := http.Get(uri)
	if err != nil {
		return redactURLError(err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: %s", resp.Status)
	}

	// Create the file
	out, err := os.Create(filepath)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()

	// Write the body to file
	_, err = io.Copy(out, resp.Body)
	return err
}

// redactLicenseKey masks the license_key query parameter in a URL
func redactLicenseKey(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return "[invalid URL]"
	}
	q := u.Query()
	if q.Has("license_key") {
		q.Set("license_key", "xxxxxxxxxx")
		u.RawQuery = q.Encode()
	}

	return u.String()
}

// redactURLError masks the license key in the URL that net/http
// includes in its errors, so it is not printed or logged
func redactURLError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		ue.URL = redactLicenseKey(ue.URL)
	}

	return err
}

// IsFile returns if a path is a file
func isFile(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.Mode().IsRegular()
}

// IsDir returns whether a path is a directory
func isDir(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.IsDir()
}

// Verbose displays debug information with `-v`
func verbose(m string) {
	if verboseOutput {
		fmt.Println(m)
	}
}
