package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/genfile"
)

// writeExclude replaces the project-owned block in the shared Git exclude file.
func writeExclude(file string, paths []string) error {
	status, content, err := planExclude(file, paths)
	if err != nil {
		return err
	}
	if status == genfile.Create || status == genfile.Update {
		return genfile.WriteFile(file, content)
	}
	return nil
}

// planExclude leaves out a missing file when there is no block to add.
func planExclude(file string, paths []string) (genfile.Status, []byte, error) {
	infoDir := filepath.Dir(file)
	rel := filepath.Join(filepath.Base(infoDir), filepath.Base(file))
	root := filepath.Dir(infoDir)
	if msg := genfile.FileProblem(root, rel); msg != "" {
		return blockedPath(root, rel), nil, errors.New(msg)
	}
	old, err := os.ReadFile(file)
	missing := os.IsNotExist(err)
	if err != nil && !missing {
		return genfile.Conflict, nil, err
	}
	if missing && len(paths) == 0 {
		return "", nil, nil
	}
	content, err := excludeContent(file, string(old), paths)
	if err != nil {
		return genfile.Conflict, nil, err
	}
	if missing {
		return genfile.Create, []byte(content), nil
	}
	if content == string(old) {
		return genfile.Unchanged, nil, nil
	}
	return genfile.Update, []byte(content), nil
}

func excludeContent(file, old string, paths []string) (string, error) {
	var outside strings.Builder
	begin, end := false, false
	for _, line := range strings.SplitAfter(old, "\n") {
		switch strings.TrimRight(line, "\r\n") {
		case brand.GitignoreBegin:
			if begin {
				return "", fmt.Errorf("duplicate begin marker in %s", file)
			}
			begin = true
		case brand.GitignoreEnd:
			if !begin || end {
				return "", fmt.Errorf("unmatched end marker in %s", file)
			}
			end = true
		default:
			if !begin || end {
				outside.WriteString(line)
			}
		}
	}
	if begin != end {
		return "", fmt.Errorf("unmatched begin marker in %s", file)
	}
	if len(paths) > 0 {
		if outside.Len() > 0 && !strings.HasSuffix(outside.String(), "\n") {
			outside.WriteByte('\n')
		}
		slices.Sort(paths)
		fmt.Fprintln(&outside, brand.GitignoreBegin)
		for _, p := range paths {
			fmt.Fprintln(&outside, p)
		}
		fmt.Fprintln(&outside, brand.GitignoreEnd)
	}
	return outside.String(), nil
}
