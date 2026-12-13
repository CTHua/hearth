import McpTab from "./McpTab";
import MineTab from "./MineTab";
import ProblemBanner from "./ProblemBanner";
import ReposTab from "./ReposTab";
import SkillsTab from "./SkillsTab";
import type { HomeSnapshot } from "../lib/api";

export type HomeTab = "mine" | "repos" | "skills" | "mcp";

const TABS: { id: HomeTab; label: string }[] = [
  { id: "mine", label: "Mine" },
  { id: "repos", label: "Repos" },
  { id: "skills", label: "Skills" },
  { id: "mcp", label: "MCP" },
];

export interface HomeViewProps {
  home: HomeSnapshot;
  tab: HomeTab;
  onTab: (tab: HomeTab) => void;
  /** Mine's Problems only filter. */
  problemsOnly: boolean;
  onProblemsOnly: (on: boolean) => void;
}

export default function HomeView({ home, tab, onTab, problemsOnly, onProblemsOnly }: HomeViewProps) {
  const problems = home.problems ?? [];
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <nav className="flex items-center gap-1 border-b border-line px-8" role="tablist">
        {TABS.map((item, i) => (
          <div key={item.id} className="flex items-center">
            {/* The team tabs edit hearth.toml; Mine edits the personal file. */}
            {i === 1 && <span className="mx-2 h-4 w-px bg-line-2" aria-hidden />}
            {i === 1 && <span className="mr-1 text-[11px] uppercase tracking-wide text-muted">team</span>}
            <button
              type="button"
              role="tab"
              aria-selected={tab === item.id}
              onClick={() => onTab(item.id)}
              className={`-mb-px border-b-2 px-3 py-2 text-[13px] transition-colors ${
                tab === item.id
                  ? "border-accent font-medium text-ink"
                  : "border-transparent text-muted hover:text-ink"
              }`}
            >
              {item.label}
            </button>
          </div>
        ))}
        <span className="ml-auto text-xs text-muted">
          {tab === "mine" ? "hearth.local.toml" : "hearth.toml"}
        </span>
      </nav>
      <div className="min-h-0 flex-1 space-y-4 overflow-y-auto px-8 py-4">
        {problems.map((problem, i) => (
          <ProblemBanner key={i} problem={problem} tone="warn" />
        ))}
        {tab === "mine" && <MineTab home={home} problemsOnly={problemsOnly} onProblemsOnly={onProblemsOnly} />}
        {tab === "repos" && <ReposTab home={home} />}
        {tab === "skills" && <SkillsTab home={home} />}
        {tab === "mcp" && <McpTab home={home} />}
      </div>
    </div>
  );
}
