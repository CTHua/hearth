import { JOB_SYNC_PROJECT } from "./api";
import type { JobResult, ProjectSkill } from "./api";
import { isModifiedCheckout } from "./health";
import type { HealthInput } from "./health";
import { sameRoot } from "./open-tabs";

/**
 * Skills of the project at root whose store checkout the last sync found
 * changed by hand, by name, with the failure message. A skill row never shows
 * this (its state can still be ok); only the sync's failures do. Known
 * limit: only the newest job's result is kept, so the next job of any kind
 * clears it; the next sync of this project reports it again.
 */
export function modifiedCheckouts(result: JobResult | null, root: string): ReadonlyMap<string, string> {
  const modified = new Map<string, string>();
  if (result === null || result.kind !== JOB_SYNC_PROJECT || !sameRoot(result.path, root)) return modified;
  for (const failure of result.sync?.failures ?? []) {
    if (isModifiedCheckout(failure.message)) modified.set(failure.name, failure.message);
  }
  return modified;
}

/**
 * What the health bar, the section index and Problems only read of a project
 * skill. A failure applies only while the skill still uses the checkout it
 * names: store directories end in "@<full commit>" (internal/store), so after
 * a pin change the old checkout's failure no longer matches.
 */
export function projectSkillHealth(skill: ProjectSkill, modified: ReadonlyMap<string, string>): HealthInput {
  const failure = modified.get(skill.name);
  const current = failure !== undefined && skill.commit !== "" && failure.includes(`@${skill.commit}`);
  return { status: skill.status, detail: current ? failure : skill.detail };
}
