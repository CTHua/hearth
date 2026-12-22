package build_test

import (
	"regexp"
	"strings"
	"testing"
)

var button = regexp.MustCompile(`(?is)<button\b[^>]*>(.*?)</button>`)

// The carousel is a section with no section inside it, so it ends at the
// first closing tag. The slides are cut at their own start tags.
func carouselParts(t *testing.T, body string) (whole string, slides []string) {
	t.Helper()
	const role = `aria-roledescription="carousel"`
	start := strings.Index(body, role)
	if start < 0 || strings.Count(body, role) != 1 {
		t.Fatalf("want one carousel, got %d", strings.Count(body, role))
	}
	start = strings.LastIndex(body[:start], "<")
	end := strings.Index(body[start:], "</section>")
	if end < 0 {
		t.Fatal("carousel has no end")
	}
	whole = body[start : start+end]
	slides = strings.Split(whole, `aria-roledescription="slide"`)[1:]
	return whole, slides
}

func named(t *testing.T, elements []attributes, role string) []attributes {
	t.Helper()
	var found []attributes
	for _, a := range elements {
		if a["aria-roledescription"] != role {
			continue
		}
		if strings.TrimSpace(a["aria-label"]) == "" {
			t.Errorf("%s has no aria-label: %v", role, a)
		}
		found = append(found, a)
	}
	return found
}

// site.js finds the picture for a theme by "-light-" or "-dark-" in the file
// name, shows the controls by removing hidden, and reads every word it
// announces from these attributes.
func TestHeroCarousel(t *testing.T) {
	out := generate(t, "", "")
	words := map[string][]string{}
	for _, name := range []string{english, chinese} {
		t.Run(name, func(t *testing.T) {
			body := out[name]
			whole, slides := carouselParts(t, body)
			elements := tags(whole)
			all := append(elements["section"], elements["div"]...)
			region := named(t, all, "carousel")
			groups := named(t, all, "slide")
			if len(region) != 1 || len(groups) != 2 || len(slides) != 2 {
				t.Fatalf("got %d carousels and %d slides, want 1 and 2", len(region), len(groups))
			}
			if groups[0]["aria-label"] == groups[1]["aria-label"] {
				t.Errorf("both slides are named %q", groups[0]["aria-label"])
			}
			say := []string{region[0]["aria-label"]}

			for i, slide := range slides {
				inside := tags(slide)
				images, sources := inside["img"], inside["source"]
				if len(images) != 1 || len(sources) != 1 {
					t.Fatalf("slide %d has %d img and %d source, want one each", i+1, len(images), len(sources))
				}
				img, source := images[0], sources[0]
				if img["width"] != "1920" || img["height"] != "1170" || strings.TrimSpace(img["alt"]) == "" {
					t.Errorf("slide %d image needs width 1920, height 1170 and alt text: %v", i+1, img)
				}
				// A lazy picture inside the scroller may load only once it is
				// scrolled to, so the first rotation would show an empty slide.
				if _, lazy := img["loading"]; lazy {
					t.Errorf("slide %d image sets loading", i+1)
				}
				if want := []string{"high", "low"}[i]; img["fetchpriority"] != want {
					t.Errorf("slide %d image has fetchpriority %q, want %q", i+1, img["fetchpriority"], want)
				}
				if !strings.Contains(img["src"], "-light-") || !strings.Contains(source["srcset"], "-dark-") ||
					strings.Contains(source["srcset"], "-light-") || !strings.Contains(source["media"], "dark") {
					t.Errorf("slide %d needs a light img and a dark source: %v %v", i+1, img, source)
				}
				say = append(say, img["alt"])
			}

			buttons := elements["button"]
			texts := button.FindAllStringSubmatch(whole, -1)
			if len(buttons) != len(slides)+1 || len(texts) != len(buttons) {
				t.Fatalf("got %d buttons, want one to pause and one per slide", len(buttons))
			}
			tab := 0
			for i, a := range buttons {
				if a["type"] != "button" {
					t.Errorf("button %d is not type=button", i+1)
				}
				pause, isRotate := a["data-pause"]
				if isRotate {
					if pause == "" || a["data-play"] == "" || pause == a["data-play"] || a["aria-label"] != pause {
						t.Errorf("rotation button needs two names and starts as pause: %v", a)
					}
					say = append(say, pause, a["data-play"])
					continue
				}
				// The status text after a manual switch is the slide's
				// data-name, so it has to be the name on its tab.
				text := visibleText(texts[i][1])
				if text == "" || text != groups[tab]["data-name"] {
					t.Errorf("tab %d reads %q, slide is named %q", tab+1, text, groups[tab]["data-name"])
				}
				if _, current := a["aria-current"]; current != (tab == 0) {
					t.Errorf("tab %d: aria-current present=%v", tab+1, current)
				}
				say = append(say, text)
				tab++
			}
			if tab != len(slides) {
				t.Errorf("got %d tabs for %d slides", tab, len(slides))
			}
			if strings.Count(body, `aria-current="true"`) != 1 || strings.Count(body, `fetchpriority="high"`) != 1 {
				t.Error("want one aria-current and one high-priority image on the page")
			}

			hidden, status := 0, 0
			for _, a := range append(elements["div"], elements["span"]...) {
				if _, ok := a["hidden"]; ok {
					hidden++
				}
				if a["role"] == "status" {
					status++
				}
			}
			if hidden != 1 || status != 1 {
				t.Errorf("got %d hidden containers and %d status elements, want one each", hidden, status)
			}
			words[name] = say
		})
	}
	for i, word := range words[english] {
		if i < len(words[chinese]) && word == words[chinese][i] {
			t.Errorf("both languages say %q", word)
		}
	}
}
