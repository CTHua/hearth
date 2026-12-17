package backend

type FolderSnapshot struct {
	Mode           string           `json:"mode"`
	Root           string           `json:"root"`
	Home           *HomeSnapshot    `json:"home"`
	Project        *ProjectSnapshot `json:"project"`
	UpgradeChanges []UpgradeChange  `json:"upgradeChanges"`
	UpgradeProblem *Problem         `json:"upgradeProblem"`
	// HistoryProblem is set when the folder opened but the recent list could
	// not be updated; the snapshot is still valid.
	HistoryProblem *Problem `json:"historyProblem"`
}

type HomeSnapshot struct {
	Mine     Mine         `json:"mine"`
	Team     Team         `json:"team"`
	Changes  []TeamChange `json:"changes"`
	Problems []Problem    `json:"problems"`
}

type Mine struct {
	Protocol        string         `json:"protocol"`
	Agents          []string       `json:"agents"`
	AvailableAgents []string       `json:"availableAgents"`
	Warnings        []string       `json:"warnings"`
	Repos           []MineRepo     `json:"repos"`
	Skills          []MineSkill    `json:"skills"`
	MCP             []MineMCP      `json:"mcp"`
	Subagents       []MineSubagent `json:"subagents"`
}

type MineRepo struct {
	Name     string `json:"name"`
	Group    string `json:"group"`
	Path     string `json:"path"`
	Selected bool   `json:"selected"`
	Status   string `json:"status"`
	Detail   string `json:"detail"`
}

type MineSkill struct {
	Name     string `json:"name"`
	Group    string `json:"group"`
	Source   string `json:"source"`
	Selected bool   `json:"selected"`
	Status   string `json:"status"`
	Detail   string `json:"detail"`
	Invalid  string `json:"invalid"`
}

type MineMCP struct {
	Name      string   `json:"name"`
	Transport string   `json:"transport"`
	Selected  bool     `json:"selected"`
	Stale     bool     `json:"stale"`
	Status    string   `json:"status"`
	Detail    string   `json:"detail"`
	Warnings  []string `json:"warnings"`
}

type MineSubagent struct {
	Name     string `json:"name"`
	Selected bool   `json:"selected"`
	Stale    bool   `json:"stale"`
	Status   string `json:"status"`
	Detail   string `json:"detail"`
	Invalid  string `json:"invalid"`
}

type Team struct {
	Repos  []TeamRepo  `json:"repos"`
	Skills []TeamSkill `json:"skills"`
	MCP    []TeamMCP   `json:"mcp"`
}

type TeamRepo struct {
	Name        string `json:"name"`
	Group       string `json:"group"`
	Branch      string `json:"branch"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Detail      string `json:"detail"`
}

type TeamSkill struct {
	Name        string `json:"name"`
	Commit      string `json:"commit"`
	Subdir      string `json:"subdir"`
	MemberCount int    `json:"memberCount"`
	URL         string `json:"url"`
}

type TeamMCP struct {
	Name      string   `json:"name"`
	Transport string   `json:"transport"`
	Command   string   `json:"command"`
	Args      []string `json:"args"`
	URL       string   `json:"url"`
	EnvNames  []string `json:"envNames"`
}

type TeamChange struct {
	Table string `json:"table"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
}

type ProjectSnapshot struct {
	Key       string         `json:"key"`
	Root      string         `json:"root"`
	Agents    []string       `json:"agents"`
	AgentsSet bool           `json:"agentsSet"`
	Skills    []ProjectSkill `json:"skills"`
	EmptyHint string         `json:"emptyHint"`
}

type ProjectSkill struct {
	Name       string `json:"name"`
	Builtin    bool   `json:"builtin"`
	Group      string `json:"group"`
	Enabled    bool   `json:"enabled"`
	Commit     string `json:"commit"`
	ProjectPin bool   `json:"projectPin"`
	Status     string `json:"status"`
	Detail     string `json:"detail"`
	Invalid    string `json:"invalid"`
}

type MachineSnapshot struct {
	Catalog  []CatalogSkill      `json:"catalog"`
	Projects []RegisteredProject `json:"projects"`
	Store    []StoreVersion      `json:"store"`
}

type CatalogSkill struct {
	Name    string `json:"name"`
	Group   string `json:"group"`
	Commit  string `json:"commit"`
	Enabled bool   `json:"enabled"`
}

type RegisteredProject struct {
	Path   string            `json:"path"`
	Skills []string          `json:"skills"`
	Pins   map[string]string `json:"pins"`
}

type StoreVersion struct {
	Path       string `json:"path"`
	Bytes      int64  `json:"bytes"`
	Projects   int    `json:"projects"`
	CatalogPin bool   `json:"catalogPin"`
}

type Folder struct {
	Path       string `json:"path"`
	Recent     bool   `json:"recent"`
	Registered bool   `json:"registered"`
	Missing    bool   `json:"missing"`
	// Problem is why this row cannot be read, such as a permission error.
	Problem *Problem `json:"problem"`
}

// FolderList keeps the rows that could be read when registrations could not.
type FolderList struct {
	Folders  []Folder  `json:"folders"`
	Problems []Problem `json:"problems"`
}

type Problem struct {
	Category string `json:"category"`
	Message  string `json:"message"`
}
