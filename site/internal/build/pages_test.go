package build_test

import (
	"encoding/json"
	"html"
	"maps"
	"os"
	"regexp"
	"strings"
	"testing"
)

const beaconURL = "https://static.cloudflareinsights.com/beacon.min.js"

type attributes map[string]string

// Only inspect start tags in our generated HTML. Attribute order, whitespace
// and quote style can change independently of the layout.
var (
	startTag  = regexp.MustCompile(`(?i)<([a-z][\w-]*)\b((?:[^>"']|"[^"]*"|'[^']*')*)>`)
	attribute = regexp.MustCompile(`\s+([\w:-]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+)))?`)
	markup    = regexp.MustCompile(`<[^>]+>`)
	title     = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title>`)
	footer    = regexp.MustCompile(`(?is)<footer\b[^>]*>(.*?)</footer>`)
	command   = regexp.MustCompile(`(?is)<code\b[^>]*>(.*?)</code>`)
)

func tags(body string) map[string][]attributes {
	result := make(map[string][]attributes)
	for _, tag := range startTag.FindAllStringSubmatch(body, -1) {
		name := strings.ToLower(tag[1])
		attrs := make(attributes)
		for _, attr := range attribute.FindAllStringSubmatch(tag[2], -1) {
			attrs[strings.ToLower(attr[1])] = html.UnescapeString(attr[2] + attr[3] + attr[4])
		}
		result[name] = append(result[name], attrs)
	}
	return result
}

func visibleText(body string) string {
	return strings.TrimSpace(html.UnescapeString(markup.ReplaceAllString(body, "")))
}

func installCommand(t *testing.T) string {
	t.Helper()
	readme := read(t, os.DirFS("../../.."), "README.md")
	for line := range strings.SplitSeq(readme, "\n") {
		if strings.HasSuffix(line, "| sh") && !strings.Contains(line, "HEARTH_VERSION") {
			return line
		}
	}
	t.Fatal("missing README install command")
	return ""
}

func TestHomePages(t *testing.T) {
	install := installCommand(t)
	for _, base := range []string{"", "https://example.org/", baseURL, baseURL + "/"} {
		out := generate(t, base, "")
		root := strings.TrimSuffix(base, "/") + "/"
		for name, lang := range map[string]string{english: "en", chinese: "zh-Hant-TW"} {
			t.Run(base+"/"+name, func(t *testing.T) {
				body := out[name]
				elements := tags(body)
				if roots := elements["html"]; len(roots) != 1 || roots[0]["lang"] != lang {
					t.Errorf("want html lang=%q, got %v", lang, roots)
				}
				if m := title.FindStringSubmatch(body); m == nil || visibleText(m[1]) == "" {
					t.Error("missing title")
				}
				checkInstall(t, body, install)
				want := map[string]string{}
				if base != "" {
					current := root
					if name == chinese {
						current += "zh-tw/"
					}
					want = map[string]string{
						"canonical": current, "og:url": current, "og:image": root + "img/og.png",
						"en": root, "zh-Hant": root + "zh-tw/", "x-default": root,
					}
					if out["img/og.png"] == "" {
						t.Error("missing Open Graph image")
					}
				}
				checkMetadata(t, elements, want)
			})
		}
		if base != "" {
			links := map[string]bool{}
			for _, a := range tags(out[notFound])["a"] {
				links[a["href"]] = true
			}
			if !links[root] || !links[root+"zh-tw/"] {
				t.Errorf("wrong 404 links for %s: %v", base, links)
			}
		}
	}
}

func checkInstall(t *testing.T, body, want string) {
	t.Helper()
	found := false
	// Every curl line on the page is the install command, so a typo in any
	// one of them, the file name included, fails here.
	for _, code := range command.FindAllStringSubmatch(body, -1) {
		line := strings.TrimPrefix(visibleText(code[1]), "$ ")
		if !strings.HasPrefix(line, "curl ") {
			continue
		}
		found = true
		if line != want {
			t.Errorf("got install command %q, want %q", line, want)
		}
	}
	if !found {
		t.Errorf("missing README command %q", want)
	}
}

func checkMetadata(t *testing.T, elements map[string][]attributes, want map[string]string) {
	t.Helper()
	got := map[string]string{}
	description, icon := false, false
	for _, a := range elements["meta"] {
		if a["name"] == "description" && strings.TrimSpace(a["content"]) != "" {
			description = true
		}
		if key := a["property"]; key == "og:url" || key == "og:image" {
			got[key] = a["content"]
		}
	}
	for _, a := range elements["link"] {
		switch a["rel"] {
		case "icon":
			icon = a["href"] != ""
		case "canonical":
			got["canonical"] = a["href"]
		}
		if lang, ok := a["hreflang"]; ok {
			got[lang] = a["href"]
			if a["rel"] != "alternate" {
				t.Errorf("invalid alternate link %v", a)
			}
		}
	}
	if !description || !icon {
		t.Errorf("description present=%v, favicon present=%v", description, icon)
	}
	if !maps.Equal(got, want) {
		t.Errorf("got metadata %v, want %v", got, want)
	}
}

func TestAnalytics(t *testing.T) {
	const service = "Cloudflare Web Analytics"
	plain := generate(t, baseURL, "")
	tracked := generate(t, baseURL, token)
	for _, name := range []string{english, chinese, notFound} {
		if strings.Contains(plain[name], "cloudflareinsights") || strings.Contains(plain[name], service) {
			t.Errorf("%s contains analytics without a token", name)
		}
		scripts := tags(tracked[name])["script"]
		count := 0
		for _, a := range scripts {
			if a["src"] != beaconURL {
				continue
			}
			count++
			var config map[string]string
			_, deferred := a["defer"]
			err := json.Unmarshal([]byte(a["data-cf-beacon"]), &config)
			if err != nil || !deferred || config["token"] != token {
				t.Errorf("%s: invalid beacon %v", name, a)
			}
		}
		if count != 1 || len(scripts) != len(tags(plain[name])["script"])+1 {
			t.Errorf("%s: expected just one extra beacon script", name)
		}
		notice := footer.FindString(tracked[name])
		if !strings.Contains(notice, service) || !strings.Contains(notice, "cookie") {
			t.Errorf("%s: missing footer notice", name)
		}
	}
}
