// The same checks and messages as the TUI forms (internal/tui/model.go,
// internal/tui/team.go) and gui/backend/forms.go, which repeats them.
import { APP_NAME } from "./brand";
import type { MCPForm, RepoForm, SkillForm } from "./api";

export const MSG_URL_REQUIRED = "the URL is required";
export const MSG_MCP_BOTH = "fill command for a stdio server or URL for an http one, not both";
export const MSG_MCP_NEITHER = "fill command for a stdio server or URL for an http one";
export const MSG_MCP_ENV_ON_URL = `env vars are for stdio servers; give an http server's token with \`${APP_NAME} mcp add --url\``;

export const MSG_MCP_QUOTES = `quotes are not supported here; add a server whose arguments have spaces or quotes with \`${APP_NAME} mcp add <name> -- <command> [args...]\``;

const ENV_SEP = ",";
// Straight quotes, and the curly ones macOS may type in their place.
const QUOTES = /["'\u201c\u201d\u2018\u2019]/;

/** Why the form cannot be sent, or null when it can. */
export function checkRepo(form: RepoForm): string | null {
  return form.url.trim() === "" ? MSG_URL_REQUIRED : null;
}

export function checkSkill(form: SkillForm): string | null {
  return form.url.trim() === "" ? MSG_URL_REQUIRED : null;
}

export function checkMCP(form: MCPForm): string | null {
  const command = form.command.trim().split(/\s+/).filter((part) => part !== "");
  const url = form.url.trim();
  const env = form.env
    .split(ENV_SEP)
    .map((name) => name.trim())
    .filter((name) => name !== "");
  if (command.length > 0 && url !== "") return MSG_MCP_BOTH;
  if (command.length === 0 && url === "") return MSG_MCP_NEITHER;
  if (url !== "" && env.length > 0) return MSG_MCP_ENV_ON_URL;
  if (QUOTES.test(form.command)) return MSG_MCP_QUOTES;
  return null;
}
