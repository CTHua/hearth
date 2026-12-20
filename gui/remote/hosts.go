// Package remote connects the desktop to one backend at a time over SSH.
package remote

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/CTHua/hearth/internal/apperr"
	"github.com/CTHua/hearth/internal/brand"
)

// Target is also the key for tabs and other per-host preferences.
type Host struct {
	Target string `json:"target"`
	Path   string `json:"path"`
}

func (h Host) validate() error {
	if h.Target == "" || strings.HasPrefix(h.Target, "-") || strings.ContainsFunc(h.Target, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) {
		return apperr.New(apperr.Usage, "enter an SSH target without leading dashes, spaces or control characters")
	}
	if h.Path != "" && (!strings.HasPrefix(h.Path, "/") || strings.ContainsRune(h.Path, 0)) {
		return apperr.New(apperr.Usage, "enter an absolute path to %s", brand.Name)
	}
	return nil
}

func hostFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, brand.Name, "gui-hosts.json"), nil
}

func ListHosts() ([]Host, error) {
	path, err := hostFile()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return []Host{}, nil
	}
	if err != nil {
		return nil, err
	}
	var hosts []Host
	if err := json.Unmarshal(data, &hosts); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for _, host := range hosts {
		if err := host.validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return hosts, nil
}

func lookup(hosts []Host, target string) int {
	return slices.IndexFunc(hosts, func(h Host) bool { return h.Target == target })
}

func saveHosts(hosts []Host) error {
	path, err := hostFile()
	if err != nil {
		return err
	}
	data, err := json.Marshal(hosts)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	const private = 0o700
	if err := os.MkdirAll(dir, private); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("expected a directory at %s", dir)
	}
	if err := os.Chmod(dir, private); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".hosts-*")
	if err != nil {
		return err
	}
	_, writeErr := tmp.Write(append(data, '\n'))
	err = errors.Join(writeErr, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}

// Suggestions only reads literal aliases. SSH itself interprets conditions,
// variables and connection options when the user actually connects.
func Suggestions() ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	base := filepath.Join(home, ".ssh")
	seen := make(map[string]bool)
	listed := make(map[string]bool)
	names := []string{}
	var read func(string, int) error
	read = func(path string, depth int) error {
		// Match OpenSSH's nesting bound even for cycles through symlinks.
		if depth > 16 || seen[path] {
			return nil
		}
		seen[path] = true
		info, err := os.Stat(path)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			i := strings.IndexAny(line, " \t=")
			if i < 1 {
				continue
			}
			key := strings.ToLower(line[:i])
			if key != "include" && key != "host" {
				continue
			}
			for _, arg := range configWords(strings.TrimLeft(line[i:], " \t=")) {
				if key == "host" {
					host := Host{Target: arg}
					if !strings.ContainsAny(arg, "*?!") && host.validate() == nil && !listed[arg] {
						listed[arg] = true
						names = append(names, arg)
					}
					continue
				}
				switch {
				case strings.HasPrefix(arg, "~/"):
					arg = filepath.Join(home, arg[2:])
				case !filepath.IsAbs(arg):
					arg = filepath.Join(base, arg)
				}
				matches, err := filepath.Glob(arg)
				if err != nil {
					return err
				}
				for _, match := range matches {
					if err := read(match, depth+1); err != nil {
						return err
					}
				}
			}
		}
		return scanner.Err()
	}
	err = read(filepath.Join(base, "config"), 0)
	return names, err
}

func configWords(line string) []string {
	var words []string
	var word strings.Builder
	var quote rune
	escaped := false
	for _, r := range line {
		switch {
		case escaped:
			word.WriteRune(r)
			escaped = false
		case r == '\\':
			escaped = true
		case r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '"' || r == '\'':
			quote = r
		case r == '#':
			if word.Len() != 0 {
				words = append(words, word.String())
			}
			return words
		case unicode.IsSpace(r):
			if word.Len() != 0 {
				words = append(words, word.String())
				word.Reset()
			}
		default:
			word.WriteRune(r)
		}
	}
	if word.Len() != 0 {
		words = append(words, word.String())
	}
	return words
}
