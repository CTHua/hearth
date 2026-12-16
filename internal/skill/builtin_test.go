package skill_test

import (
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/skill"
)

func TestPersonalBuiltinContent(t *testing.T) {
	text := skill.PersonalBuiltin()
	front, body, found := strings.Cut(text, "\n---\n")
	if !found || !strings.HasPrefix(front, "---\n") {
		t.Fatal("missing frontmatter")
	}
	var fields struct {
		Name        string
		Description string
	}
	if err := yaml.Unmarshal([]byte(front), &fields); err != nil {
		t.Fatal(err)
	}
	if fields.Name != brand.BuiltinSkill || strings.TrimSpace(fields.Description) == "" {
		t.Fatal(fields)
	}
	for _, cmd := range []string{
		"skill add", "skill update", "skill remove", "skill list", "skill enable", "skill disable",
		"skill pin", "skill unpin", "sync", "project list", "project remove", "store list", "store prune",
	} {
		if !strings.Contains(body, brand.Name+" "+cmd) {
			t.Errorf("missing command %q", cmd)
		}
	}
	lower := strings.ToLower(text)
	for _, forbidden := range []string{
		"repo add", "mcp", "subagent", "config agents", "config protocol", "doctor", "upgrade", brand.TeamFile, brand.LocalFile,
	} {
		if strings.Contains(lower, forbidden) {
			t.Errorf("unexpected %q", forbidden)
		}
	}
	for _, pattern := range []string{
		`[^\x00-\x7f]`, // The English instructions use ASCII throughout.
		`(?i)/(users|home|private|tmp|var|volumes)/|[a-z]:\\`,
		`(?i)://|www\.|git@|[\w.%+-]+@[\w.-]+\.[a-z]+`,
	} {
		if match := regexp.MustCompile(pattern).FindString(text); match != "" {
			t.Errorf("unexpected text %q", match)
		}
	}
}
