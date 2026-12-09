// Notes and hints shared by the forms; the wording follows internal/tui/form.go.
import type { Problem } from "./api";

// apperr.Usage, the category the backend gives the same refusals.
const USAGE = "usage";

export const NETWORK_PENDING = "Asking the remote…";

export const HINT_URL = "git@host:org/repo.git or https://...";
export const HINT_REMOTE_HEAD = "the remote's HEAD (needs the network)";
export const HINT_FIND_SKILLS = "blank finds every SKILL.md; . is the top";
export const HINT_FROM_SKILLS = "from what is found";
export const NOTE_SKILL =
  "A blank subdir lists the repo's skills: one is added alone, several as a group. A blank commit pins the remote's HEAD.";
export const NOTE_UPDATE_SKILL = "A blank commit moves the pin to the remote's HEAD.";

/** A refusal found before the form is sent, shown like the backend's. */
export function usageProblem(message: string): Problem {
  return { category: USAGE, message };
}
