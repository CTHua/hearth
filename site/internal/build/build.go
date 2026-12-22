// Package build renders templates/index.html with templates/en.html and
// templates/zh-tw.html in turn. Each language file contains the same set
// of {{define "key"}} blocks. Use {{template "key" .}} for translated copy.
// Keep commands, code samples and terminal output in the shared layout.
// templates/404.html can use the English layout's definitions and data.
//
// .Code is en or zh-tw, .Lang is en or zh-Hant-TW, .Root is ./ or ../
// (including the slash), and .Other links to the other home page.
// .Canonical, .EnglishURL, .ChineseURL, .DefaultURL and .ImageURL are
// absolute URLs for the current page, en, zh-Hant, x-default and og:image.
// They are empty without a base URL. .BeaconToken is empty unless supplied.
// Use .Root for assets under static/, which is copied to the output root.
package build

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	index      = "index.html"
	notFound   = "404.html"
	chineseDir = "zh-tw/"

	dirPerm  fs.FileMode = 0o755
	filePerm fs.FileMode = 0o644
)

var validToken = regexp.MustCompile(`^[a-zA-Z0-9]+$`)

// Options specifies the sources, output directory and optional deployment settings.
type Options struct {
	Source      fs.FS
	Out         string
	BaseURL     string
	BeaconToken string
}

type page struct {
	Code        string
	Lang        string
	Root        string
	Other       string
	Canonical   string
	EnglishURL  string
	ChineseURL  string
	DefaultURL  string
	ImageURL    string
	BeaconToken string
}

// Build writes both home pages, a bilingual error page and the static assets.
// Out must be missing or empty. Template errors leave it untouched.
func Build(opts Options) error {
	if opts.Out == "" {
		return errors.New("-out is required")
	}
	if opts.BeaconToken != "" && !validToken.MatchString(opts.BeaconToken) {
		return errors.New("-beacon-token must contain only ASCII letters and digits")
	}

	pages, err := render(opts)
	if err != nil {
		return err
	}
	static, err := fs.Sub(opts.Source, "static")
	if err != nil {
		return err
	}
	// Only an existing path can be resolved by the file system, symlinks and
	// ".." included, so create it first. The empty check and every write then
	// use that one resolved directory: a/../out may name another directory
	// than out, and may not name any until a exists.
	if err := os.MkdirAll(opts.Out, dirPerm); err != nil {
		return err
	}
	out, err := filepath.EvalSymlinks(opts.Out)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("%s is not empty", opts.Out)
	}
	if err := os.CopyFS(out, static); err != nil {
		return err
	}
	for name, body := range pages {
		target := filepath.Join(out, name)
		if err := os.MkdirAll(filepath.Dir(target), dirPerm); err != nil {
			return err
		}
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, filePerm)
		if err != nil {
			return err
		}
		_, writeErr := f.Write(body)
		if err := errors.Join(writeErr, f.Close()); err != nil {
			return err
		}
	}
	return nil
}

func pageData(opts Options) (page, page, error) {
	common := page{BeaconToken: opts.BeaconToken}
	if opts.BaseURL != "" {
		u, err := url.Parse(opts.BaseURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" ||
			u.User != nil || strings.ContainsAny(opts.BaseURL, "?#") {
			return page{}, page{}, errors.New("-base-url must be an HTTP(S) URL without credentials, query or fragment")
		}
		common.EnglishURL = strings.TrimRight(u.String(), "/") + "/"
		common.ChineseURL = common.EnglishURL + chineseDir
		common.DefaultURL = common.EnglishURL
		common.ImageURL = common.EnglishURL + "img/og.png"
	}
	en, zh := common, common
	en.Code, en.Lang, en.Root, en.Other = "en", "en", "./", chineseDir
	zh.Code, zh.Lang, zh.Root, zh.Other = "zh-tw", "zh-Hant-TW", "../", "../"
	en.Canonical = en.EnglishURL
	zh.Canonical = zh.ChineseURL
	return en, zh, nil
}

func render(opts Options) (map[string][]byte, error) {
	en, zh, err := pageData(opts)
	if err != nil {
		return nil, err
	}
	english, err := template.ParseFS(opts.Source, "templates/en.html")
	if err != nil {
		return nil, err
	}
	chinese, err := template.ParseFS(opts.Source, "templates/zh-tw.html")
	if err != nil {
		return nil, err
	}
	if err := errors.Join(missingKeys(english, chinese), missingKeys(chinese, english)); err != nil {
		return nil, err
	}
	if _, err := english.ParseFS(opts.Source, "templates/"+index, "templates/"+notFound); err != nil {
		return nil, err
	}
	if _, err := chinese.ParseFS(opts.Source, "templates/"+index); err != nil {
		return nil, err
	}

	pages := make(map[string][]byte)
	for _, output := range []struct {
		name   string
		layout *template.Template
		data   page
	}{
		{index, english, en},
		{chineseDir + index, chinese, zh},
		{notFound, english, en},
	} {
		var buf bytes.Buffer
		err := output.layout.ExecuteTemplate(&buf, filepath.Base(output.name), output.data)
		if err != nil {
			return nil, fmt.Errorf("render %s: %w", output.name, err)
		}
		pages[output.name] = buf.Bytes()
	}
	return pages, nil
}

func missingKeys(from, to *template.Template) error {
	var errs []error
	for _, block := range from.Templates() {
		if block != from && to.Lookup(block.Name()) == nil {
			errs = append(errs, fmt.Errorf("%s is missing key %q", to.Name(), block.Name()))
		}
	}
	return errors.Join(errs...)
}
