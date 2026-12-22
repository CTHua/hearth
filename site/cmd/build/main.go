// Command build renders the static website.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/CTHua/hearth/site"
	"github.com/CTHua/hearth/site/internal/build"
)

func main() {
	opts := build.Options{Source: site.Files}
	flag.StringVar(&opts.Out, "out", "", "missing or empty output directory (required)")
	flag.StringVar(&opts.BaseURL, "base-url", "", "absolute site URL, including any path prefix")
	flag.StringVar(&opts.BeaconToken, "beacon-token", "", "Cloudflare Web Analytics token")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := build.Build(opts); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
