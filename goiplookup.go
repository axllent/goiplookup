// Package main is the main application
package main

import (
	"fmt"
	"os"

	"github.com/axllent/ghru/v2"
	flag "github.com/spf13/pflag"
)

// ghruConfig returns the self-updater configuration. The archive name must
// match the release assets built by .github/workflows/release-build.yml
func ghruConfig() ghru.Config {
	return ghru.Config{
		Repo:           "axllent/goiplookup",
		ArchiveName:    "goiplookup-{{.OS}}-{{.Arch}}",
		BinaryName:     "goiplookup",
		CurrentVersion: version,
	}
}

// Flags
var (
	country       bool
	iso           bool
	showHelp      bool
	verboseOutput bool
	showVersion   bool
	dataDir       string
	licenseKey    string // GeoLite2 license key for updating
	version       = "dev"
)

// Main function
func main() {

	p := "/usr/share/GeoIP"
	if isDir("/usr/local/share/GeoIP") {
		// alternate default path for OSX or custom
		p = "/usr/local/share/GeoIP"
	}
	flag.StringVarP(&dataDir, "dir", "d", p, "database directory or file")

	flag.BoolVarP(&country, "country", "c", false, "return country name")
	flag.BoolVarP(&iso, "iso", "i", false, "return country iso code")
	flag.BoolVarP(&showHelp, "help", "h", false, "show help")
	flag.BoolVarP(&verboseOutput, "verbose", "v", false, "verbose/debug output")
	flag.BoolVarP(&showVersion, "version", "V", false, "show version number")

	// parse flags
	flag.Parse()

	if showVersion {
		fmt.Printf("Version %s\n", version)

		conf := ghruConfig()
		latest, err := conf.Latest()
		if err == nil && latest.IsNewerThan(version) {
			fmt.Printf("Update available: %s\nRun `%s self-update` to update\n", latest.Tag, os.Args[0])
		}
		os.Exit(0)
	}

	if len(flag.Args()) != 1 || showHelp {
		showUsage()
		return
	}

	lookup := flag.Args()[0]

	switch lookup {
	case "db-update":
		// update database
		updateGeoLite2Country()
	case "self-update":
		// update app if needed
		conf := ghruConfig()
		rel, err := conf.SelfUpdate()
		if err != nil {
			fmt.Println(err.Error())
			os.Exit(1)
		}
		fmt.Printf("Updated %s to version %s\n", os.Args[0], rel.Tag)
		os.Exit(0)
	default:
		// lookup ip/hostname
		lookupAddr(lookup)
	}
}

// ShowUsage prints the help function
var showUsage = func() {
	fmt.Printf("Usage: %s [-i] [-c] [-d <database directory>] <ipaddress|hostname|db-update|self-update>\n", os.Args[0])
	fmt.Println("\nGoiplookup uses the GeoLite2-Country database to find the Country that an IP address or hostname originates from.")
	fmt.Println("\nOptions:")
	flag.PrintDefaults()
	fmt.Println("\nExamples:")
	fmt.Printf("%s 8.8.8.8               # Return the country ISO code and name\n", os.Args[0])
	fmt.Printf("%s -d ~/GeoIP 8.8.8.8    # Use a different database directory\n", os.Args[0])
	fmt.Printf("%s -i 8.8.8.8            # Return just the country ISO code\n", os.Args[0])
	fmt.Printf("%s -c 8.8.8.8            # Return just the country name\n", os.Args[0])
	fmt.Printf("%s db-update             # Update the GeoLite2-Country database (do not run more than once a month)\n", os.Args[0])
	fmt.Printf("%s self-update           # Update the GoIpLookup binary with the latest release\n", os.Args[0])
}
