package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/BurntSushi/toml"

	"github.com/CTHua/hearth/internal/brand"
	"github.com/CTHua/hearth/internal/giturl"
)

// Machine is the personal catalog shared by all worktrees on this machine.
type Machine struct {
	Version  int       `toml:"schema_version"`
	Agents   []string  `toml:"agents"`
	Skills   []Skill   `toml:"skills"`
	Projects []Project `toml:"projects"`
	// AgentsSet distinguishes explicit agents from the defaults supplied on load.
	AgentsSet bool `toml:"-"`
}

// Project records a main checkout's enabled skill names and entry pins.
type Project struct {
	Path   string            `toml:"path"`
	Skills []string          `toml:"skills"`
	Pins   map[string]string `toml:"pins,omitempty"`
}

// machineFileName is the personal config inside the personal home.
const machineFileName = "config.toml"

// MachineFile resolves the machine-wide config path.
func MachineFile() (string, error) {
	dir := os.Getenv(brand.HomeEnv)
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, brand.StateDir)
	}
	return filepath.Abs(filepath.Join(dir, machineFileName))
}

// LoadMachine supplies defaults for a missing config and rejects invalid references.
func LoadMachine(file string) (Machine, error) {
	var m Machine
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return Machine{Version: 1, Agents: Agents()}, nil
	}
	if err != nil {
		return m, err
	}
	md, err := toml.Decode(string(data), &m)
	if err != nil {
		return m, err
	}
	if keys := md.Undecoded(); len(keys) > 0 {
		return m, fmt.Errorf("unknown key %s", keys[0])
	}
	m.AgentsSet = md.IsDefined("agents")
	if !m.AgentsSet {
		m.Agents = Agents()
	}
	if err := bothSubdirs(md); err != nil {
		return m, err
	}
	return m, m.validate()
}

// bothSubdirs rejects a [[skills]] table that writes both subdir and
// subdirs, even an empty subdir, like the team file does.
func bothSubdirs(md toml.MetaData) error {
	index := -1
	var single, group bool
	for _, key := range md.Keys() {
		if len(key) == 0 || key[0] != keySkills {
			continue
		}
		if len(key) == 1 {
			index++
			single, group = false, false
			continue
		}
		single = single || key[1] == FieldSubdir
		group = group || key[1] == FieldSubdirs
		if single && group {
			return fmt.Errorf("%s[%d]: %s", keySkills, index, bothSubdirsProblem())
		}
	}
	return nil
}

func (m Machine) validate() error {
	if m.Version != 1 {
		return fmt.Errorf("unsupported schema_version %d", m.Version)
	}
	for i, a := range m.Agents {
		if slices.Contains(m.Agents[:i], a) {
			return fmt.Errorf("duplicate agent %s", a)
		}
		if !ValidAgent(a) {
			return fmt.Errorf("unknown agent %q", a)
		}
	}
	if problems := checkSkills(m.Skills, nil, nil); len(problems) > 0 {
		return problems
	}
	team := Team{Skills: m.Skills}
	for _, s := range m.Skills {
		if _, err := giturl.StoreKey(s.URL); err != nil {
			return fmt.Errorf("skill %s: %w", s.Name, err)
		}
	}
	seen := map[string]bool{}
	for i := range m.Projects {
		p := &m.Projects[i]
		if !filepath.IsAbs(p.Path) {
			return fmt.Errorf("projects[%d].path must be absolute", i)
		}
		path, err := filepath.EvalSymlinks(p.Path)
		if err == nil {
			p.Path = path
		} else if !os.IsNotExist(err) {
			return err
		}
		if seen[p.Path] {
			return fmt.Errorf("duplicate project %s", p.Path)
		}
		seen[p.Path] = true
		for i, name := range p.Skills {
			entry, found := team.FindSkill(name)
			if found && !entry.IsGroup() {
				p.Skills[i] = entry.Name
				continue
			}
			members := team.FindMembers(name)
			if len(members) > 0 {
				p.Skills[i] = MemberName(members[0].Subdir)
				continue
			}
			return fmt.Errorf("%s: unknown skill %q", p.Path, name)
		}
		for name, pin := range p.Pins {
			entry, found := team.FindSkill(name)
			if !found || entry.Name != name || !commitRE.MatchString(pin) {
				return fmt.Errorf("%s: invalid pin %s", p.Path, name)
			}
		}
	}
	return nil
}

// Project returns the registered selection, or a new empty selection for key.
func (m Machine) Project(key string) Project {
	p, _ := m.LookupProject(key)
	return p
}

// LookupProject also reports whether the project is registered, even if
// it has no selected skills or pins.
func (m Machine) LookupProject(key string) (Project, bool) {
	for _, p := range m.Projects {
		if p.Path == key {
			return p, true
		}
	}
	return Project{Path: key}, false
}

// Save validates the entire catalog before replacing the personal file.
func (m Machine) Save(file string) error {
	if err := m.validate(); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := encode(&buf, m); err != nil {
		return err
	}
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return writeFile(file, buf.Bytes())
}
