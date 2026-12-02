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
	infoDir := filepath.Dir(file)
	rel := filepath.Join(filepath.Base(infoDir), filepath.Base(file))
	if msg := genfile.FileProblem(filepath.Dir(infoDir), rel); msg != "" {
		return errors.New(msg)
	}
	old, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var outside strings.Builder
	begin, end := false, false
	for _, line := range strings.SplitAfter(string(old), "\n") {
		switch strings.TrimRight(line, "\r\n") {
		case brand.GitignoreBegin:
			if begin {
				return fmt.Errorf("duplicate begin marker in %s", file)
			}
			begin = true
		case brand.GitignoreEnd:
			if !begin || end {
				return fmt.Errorf("unmatched end marker in %s", file)
			}
			end = true
		default:
			if !begin || end {
				outside.WriteString(line)
			}
		}
	}
	if begin != end {
		return fmt.Errorf("unmatched begin marker in %s", file)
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
	if outside.String() == string(old) {
		return nil
	}
	return genfile.WriteFile(file, []byte(outside.String()))
}
