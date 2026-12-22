package build_test

import (
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CTHua/hearth/site"
	"github.com/CTHua/hearth/site/internal/build"
)

const (
	baseURL  = "https://example.org/subdir"
	token    = "Test0123456789abcdef"
	english  = "index.html"
	chinese  = "zh-tw/index.html"
	notFound = "404.html"
)

func read(t *testing.T, source fs.FS, name string) string {
	t.Helper()
	data, err := fs.ReadFile(source, name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func files(t *testing.T, source fs.FS) map[string]string {
	t.Helper()
	got := make(map[string]string)
	err := fs.WalkDir(source, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			got[name] = read(t, source, name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func generate(t *testing.T, base, beacon string) map[string]string {
	t.Helper()
	out := t.TempDir()
	opts := build.Options{Source: site.Files, Out: out, BaseURL: base, BeaconToken: beacon}
	if err := build.Build(opts); err != nil {
		t.Fatal(err)
	}
	return files(t, os.DirFS(out))
}

func TestBuild(t *testing.T) {
	out := filepath.Join(t.TempDir(), "new")
	opts := build.Options{Source: site.Files, Out: out, BaseURL: baseURL, BeaconToken: token}
	if err := build.Build(opts); err != nil {
		t.Fatal(err)
	}
	got := files(t, os.DirFS(out))
	for _, name := range []string{english, chinese, notFound} {
		if got[name] == "" {
			t.Errorf("missing or empty %s", name)
		}
	}
	static, err := fs.Sub(site.Files, "static")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range files(t, static) {
		if body, ok := got[name]; !ok || body != want {
			t.Errorf("missing or changed asset %s", name)
		}
	}
	if !maps.Equal(got, generate(t, baseURL, token)) {
		t.Error("identical inputs produced different files")
	}
	if err := build.Build(build.Options{Source: site.Files, Out: out}); err == nil {
		t.Error("accepted non-empty output directory")
	}
	if !maps.Equal(got, files(t, os.DirFS(out))) {
		t.Error("modified non-empty output directory")
	}
}

func TestInvalidOptions(t *testing.T) {
	if err := build.Build(build.Options{Source: site.Files}); err == nil {
		t.Error("accepted missing output directory argument")
	}
	out := t.TempDir()
	if err := os.WriteFile(filepath.Join(out, "existing"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := build.Build(build.Options{Source: site.Files, Out: out}); err == nil {
		t.Error("accepted a directory containing an unrelated file")
	}
	if !maps.Equal(files(t, os.DirFS(out)), map[string]string{"existing": "keep"}) {
		t.Error("modified directory containing an unrelated file")
	}
	for _, value := range []string{"a-b", "abc\n", "a b", "é", `a"b`, "a_b"} {
		opts := build.Options{Source: site.Files, Out: t.TempDir(), BeaconToken: value}
		if err := build.Build(opts); err == nil {
			t.Errorf("accepted token %q", value)
		}
	}
	for _, value := range []string{"/relative", "https://", "//example.org", baseURL + "?q=1", baseURL + "#id"} {
		opts := build.Options{Source: site.Files, Out: t.TempDir(), BaseURL: value}
		if err := build.Build(opts); err == nil {
			t.Errorf("accepted base URL %q", value)
		}
	}
}

// The kernel resolves link/../out through the symlink to real/out, while
// dropping ".." by name gives out. Build must read the path the way the
// kernel does, for the empty check and for every write.
func TestOutputPathAcrossSymlink(t *testing.T) {
	plain := generate(t, "", "")
	kept := map[string]string{"keep": "keep"}
	for _, tc := range []struct {
		name, occupied  string
		fails           bool
		named, dropping map[string]string // real/out and out after Build
	}{
		{"the named directory is not empty", "real/out", true, kept, nil},
		{"only the other directory is not empty", "out", false, plain, kept},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for _, dir := range []string{"real/child", "real/out", "out"} {
				if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(root, tc.occupied, "keep"), []byte("keep"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(root, "real", "child"), filepath.Join(root, "link")); err != nil {
				t.Fatal(err)
			}
			// Built by hand: filepath.Join would clean the path before Build sees it.
			err := build.Build(build.Options{Source: site.Files, Out: root + "/link/../out"})
			if tc.fails != (err != nil) {
				t.Errorf("got error %v, want failure=%v", err, tc.fails)
			}
			if !maps.Equal(files(t, os.DirFS(filepath.Join(root, "real", "out"))), tc.named) {
				t.Error("wrong content in the directory the path names")
			}
			if !maps.Equal(files(t, os.DirFS(filepath.Join(root, "out"))), tc.dropping) {
				t.Error("wrong content in the directory with the same cleaned name")
			}
		})
	}
}

// missing/../out names nothing until missing exists, and then it names out.
// The empty check must see the directory the files will go into.
func TestOutputPathThroughMissingDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "out", "keep"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Built by hand: filepath.Join would clean the path before Build sees it.
	if err := build.Build(build.Options{Source: site.Files, Out: root + "/missing/../out"}); err == nil {
		t.Error("accepted a path that names a non-empty directory")
	}
	if !maps.Equal(files(t, os.DirFS(filepath.Join(root, "out"))), map[string]string{"keep": "keep"}) {
		t.Error("wrote into the non-empty directory")
	}
}

func TestTemplateErrorsLeaveNoOutput(t *testing.T) {
	for _, tc := range []struct {
		name  string
		extra string
		want  string
	}{
		{"en.html", `{{define "extra.en"}}unused{{end}}`, "extra.en"},
		{"zh-tw.html", `{{define "extra.zh"}}unused{{end}}`, "extra.zh"},
		{"404.html", `{{.MissingField}}`, "MissingField"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.CopyFS(dir, site.Files); err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(dir, "templates", tc.name)
			body := read(t, site.Files, "templates/"+tc.name) + tc.extra
			if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			out := t.TempDir()
			err := build.Build(build.Options{Source: os.DirFS(dir), Out: out})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want error naming %q", err, tc.want)
			}
			entries, err := os.ReadDir(out)
			if err != nil || len(entries) != 0 {
				t.Errorf("expected empty output directory, got %v, %v", entries, err)
			}
		})
	}
}

func TestOutputLimits(t *testing.T) {
	const kb = 1000
	budgets := map[string]int{".css": 40 * kb, ".js": 8 * kb, ".woff2": 60 * kb}
	totals := make(map[string]int)
	for name, body := range generate(t, baseURL, token) {
		for _, bad := range []string{`role="tablist"`, "Example: the team file", "data:image/", "fonts.googleapis.com"} {
			if strings.Contains(body, bad) {
				t.Errorf("%s contains %q", name, bad)
			}
		}
		totals[path.Ext(name)] += len(body)
		var limit int
		switch {
		case strings.HasSuffix(name, ".html"):
			limit = 60 * kb
		case strings.HasSuffix(name, "-1920.webp"):
			limit = 160 * kb
		case strings.HasSuffix(name, "-960.webp"):
			limit = 60 * kb
		}
		if limit != 0 && len(body) > limit {
			t.Errorf("%s is %d bytes, limit %d", name, len(body), limit)
		}
	}
	for ext, limit := range budgets {
		if totals[ext] == 0 || totals[ext] > limit {
			t.Errorf("total %s size %d bytes, want 1 to %d", ext, totals[ext], limit)
		}
	}
}
