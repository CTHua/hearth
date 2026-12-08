import Badge from "./Badge";
import ChoiceBadge from "./ChoiceBadge";
import DataTable from "./DataTable";
import Muted from "./Muted";
import Section from "./Section";
import type { MachineSnapshot } from "../lib/api";
import { formatBytes, shortSha } from "../lib/format";

export interface MachineViewProps {
  machine: MachineSnapshot;
}

export default function MachineView({ machine }: MachineViewProps) {
  const catalog = machine.catalog ?? [];
  const projects = machine.projects ?? [];
  const store = machine.store ?? [];
  const total = store.reduce((sum, version) => sum + version.bytes, 0);
  return (
    <div className="min-h-0 flex-1 space-y-6 overflow-y-auto px-5 py-4">
      <Section title="Catalog" aside={`${catalog.length} · defaults for new projects`}>
        <DataTable
          headers={["", "Skill", "Group", "Pin"]}
          empty="No skills in the catalog."
          rows={catalog.map((skill) => ({
            key: `${skill.group}:${skill.name}`,
            cells: [
              <ChoiceBadge on={skill.enabled} />,
              <span className="font-medium">{skill.name}</span>,
              <Muted>{skill.group}</Muted>,
              <code className="font-mono text-xs text-neutral-600" title={skill.commit}>
                {shortSha(skill.commit)}
              </code>,
            ],
          }))}
        />
      </Section>

      <Section title="Registered projects" aside={projects.length}>
        <DataTable
          headers={["Path", "Skills", "Pins"]}
          empty="No registered projects."
          rows={projects.map((project) => {
            const pins = Object.entries(project.pins ?? {});
            return {
              key: project.path,
              cells: [
                <span className="break-all font-mono text-xs">{project.path}</span>,
                <span className="flex flex-wrap gap-1">
                  {(project.skills ?? []).length === 0 ? (
                    <Muted>none</Muted>
                  ) : (
                    (project.skills ?? []).map((name) => (
                      <Badge key={name} tone="muted">
                        {name}
                      </Badge>
                    ))
                  )}
                </span>,
                <span className="flex flex-col gap-0.5">
                  {pins.length === 0 && <Muted>none</Muted>}
                  {pins.map(([name, commit]) => (
                    <span key={name} className="whitespace-nowrap text-xs">
                      {name}{" "}
                      <code className="font-mono text-neutral-600" title={commit}>
                        {shortSha(commit ?? "")}
                      </code>
                    </span>
                  ))}
                </span>,
              ],
            };
          })}
        />
      </Section>

      <Section title="Store" aside={`${store.length} · ${formatBytes(total)}`}>
        <DataTable
          headers={["Path", "Size", "Projects", ""]}
          empty="The store is empty."
          rows={store.map((version) => ({
            key: version.path,
            cells: [
              <span className="break-all font-mono text-xs">{version.path}</span>,
              <span className="whitespace-nowrap tabular-nums">{formatBytes(version.bytes)}</span>,
              <span className="tabular-nums">{version.projects}</span>,
              version.catalogPin ? <Badge tone="accent">catalog pin</Badge> : null,
            ],
          }))}
        />
      </Section>
    </div>
  );
}
