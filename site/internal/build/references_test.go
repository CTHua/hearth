package build_test

import (
	"net/url"
	"path"
	"regexp"
	"strings"
	"testing"
)

var (
	cssReference = regexp.MustCompile(`(?i)(?:url\(\s*["']?|@import\s*["'])([^"')\s]+)`)
	styleBlock   = regexp.MustCompile(`(?is)<style\b[^>]*>(.*?)</style>`)
	scriptBlock  = regexp.MustCompile(`(?is)<script\b[^>]*>(.*?)</script>`)
	request      = regexp.MustCompile(`\b(fetch|XMLHttpRequest)\b`)
)

func TestReferences(t *testing.T) {
	// A deployment always sets a base URL, so that output is checked too.
	for _, base := range []string{"", baseURL} {
		for _, beacon := range []string{"", token} {
			out := generate(t, base, beacon)
			for name, body := range out {
				switch path.Ext(name) {
				case ".html":
					checkPageLinks(t, out, name, base, beacon)
				case ".css":
					checkCSS(t, out, name, body)
				case ".js":
					if request.MatchString(body) {
						t.Errorf("%s contains a network request", name)
					}
				}
			}
		}
	}
}

func checkCSS(t *testing.T, out map[string]string, name, body string) {
	t.Helper()
	for _, ref := range cssReference.FindAllStringSubmatch(body, -1) {
		checkLocal(t, out, name, ref[1])
	}
}

func checkPageLinks(t *testing.T, out map[string]string, name, base, beacon string) {
	t.Helper()
	root := strings.TrimSuffix(base, "/") + "/"
	body := out[name]
	elements := tags(body)
	for _, block := range styleBlock.FindAllStringSubmatch(body, -1) {
		checkCSS(t, out, name, block[1])
	}
	for _, block := range scriptBlock.FindAllStringSubmatch(body, -1) {
		if request.MatchString(block[1]) {
			t.Errorf("%s contains a network request", name)
		}
	}
	for _, group := range elements {
		for _, a := range group {
			if style, ok := a["style"]; ok {
				checkCSS(t, out, name, style)
			}
		}
	}
	for _, a := range elements["link"] {
		if a["rel"] == "canonical" || a["hreflang"] != "" {
			continue
		}
		checkLocal(t, out, name, a["href"])
	}
	for _, kind := range []string{"img", "source", "script"} {
		for _, a := range elements[kind] {
			if src, ok := a["src"]; ok {
				if kind == "script" && beacon != "" && src == beaconURL {
					continue
				}
				checkLocal(t, out, name, src)
			}
			if set, ok := a["srcset"]; ok {
				for candidate := range strings.SplitSeq(set, ",") {
					fields := strings.Fields(candidate)
					if len(fields) == 0 {
						t.Errorf("%s contains empty srcset candidate", name)
						continue
					}
					checkLocal(t, out, name, fields[0])
				}
			}
		}
	}
	links := map[string]bool{}
	for _, a := range elements["a"] {
		href, ok := a["href"]
		if !ok {
			continue
		}
		// A link under the base URL points into the site: check it like the
		// relative link from this page to the same file.
		if rest, inSite := strings.CutPrefix(href, root); base != "" && inSite {
			up := strings.Repeat("../", strings.Count(name, "/"))
			links[checkLocal(t, out, name, "./"+up+rest)] = true
			continue
		}
		u, err := url.Parse(href)
		if err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
			continue
		}
		links[checkLocal(t, out, name, href)] = true
	}
	if name != english && !links[english] || name != chinese && !links[chinese] {
		t.Errorf("%s lacks a language link", name)
	}
}

func checkLocal(t *testing.T, out map[string]string, name, ref string) string {
	t.Helper()
	u, err := url.Parse(ref)
	if err != nil || ref == "" || u.IsAbs() || u.Host != "" || strings.HasPrefix(u.Path, "/") {
		t.Errorf("%s: expected a relative URL, got %q", name, ref)
		return ""
	}
	target := name
	if u.Path != "" {
		target = path.Join(path.Dir(name), u.Path)
		if strings.HasSuffix(u.Path, "/") || path.Base(u.Path) == "." || path.Base(u.Path) == ".." {
			target = path.Join(target, "index.html")
		}
	}
	body, ok := out[target]
	if !ok {
		t.Errorf("%s: %q points to missing file %s", name, ref, target)
	} else if u.Fragment != "" {
		for _, group := range tags(body) {
			for _, a := range group {
				if a["id"] == u.Fragment {
					return target
				}
			}
		}
		t.Errorf("%s: missing fragment for %q", name, ref)
	}
	return target
}
