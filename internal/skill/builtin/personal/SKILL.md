---
name: hearth
description: Use when a task needs to change which skills this project's agents load, add, update or remove a skill in the personal catalog, or pin a skill for this project; explains which hearth command to run instead of creating skill links or editing the personal config by hand.
---

# hearth

The agent skills of this project are managed with the `hearth` CLI. This is a personal project: a Git repo that is not inside a home repo.

- The personal config, `$HEARTH_HOME/config.toml` (default `~/.hearth/config.toml`), belongs to one person and covers all of their projects. It holds the catalog of external skills (each pinned to a commit), the agents, and for each project the enabled skills and optional pins.
- Skill checkouts live in a shared store under `$HEARTH_HOME/skills/`. This project only has links to them in `.claude/skills/` and `.agents/skills/`. The links are listed in a marked block of the repo's Git exclude file, so they are never committed.

## Rules

- Do not create, change or delete the links in `.claude/skills/` or `.agents/skills/` yourself, and do not edit anything under `$HEARTH_HOME/skills/`. Change the choice with the commands below, then run `hearth sync`.
- Do not edit `$HEARTH_HOME/config.toml` by hand for anything a command below covers. No command sets `agents`; if the user wants other agents, ask them to change `agents` in that file themselves.
- Do not change which skills are enabled, or any pin, unless the user asked for it. These choices are personal.
- The catalog is shared by every project of this user. Before `skill update` or `skill remove`, tell the user it affects their other projects too.
- If a command fails because your sandbox blocks the write (for example a read-only `.agents/` or `.git/`, the home directory, or the network), stop and ask the user to run that exact command themselves. Do not work around the sandbox.
- `hearth sync --force` and `hearth store prune` delete local changes inside store checkouts. Run them only when the user asks.
- This skill is linked in every registered project that has an agent; it cannot be turned off on its own.

## Commands

| Task | Command |
| --- | --- |
| See the catalog and what this project has enabled | `hearth skill list` |
| Enable skills for this project | `hearth skill enable <name>...`; a group's name enables all of its skills |
| Disable skills for this project | `hearth skill disable <name>...`; a group's name disables all of its enabled skills |
| Apply the choices to this worktree | `hearth sync` |
| Preview what sync would change | `hearth sync --check` (`--verbose` adds unchanged paths) |
| Apply the choices to every worktree of every registered project | `hearth sync --all` |
| Add an external skill to the catalog, pinned | `hearth skill add <url> [--name <name>] [--commit <sha>] [--subdir <dir>]...` |
| Move a catalog skill or a whole group to a new commit | `hearth skill update <name>` or `hearth skill update <group>` `[--commit <sha>]` |
| Remove a skill or a whole group from the catalog | `hearth skill remove <name>`; `<group>/<name>` picks the group when several have a skill of that name |
| Use another commit of one catalog entry in this project only | `hearth skill pin <entry> <commit>`; `<entry>` is the group's name for a group, `<commit>` a full lowercase SHA |
| Go back to the catalog's commit | `hearth skill unpin <entry>` |
| See the registered projects | `hearth project list` |
| Unregister a project and remove its links | `hearth project remove [path]` (default: this repo) |
| See the installed versions in the store | `hearth store list` |
| Remove versions nothing uses | `hearth store prune --dry-run` to preview, then `hearth store prune` |

- The first `skill enable` or `skill pin` in a repo registers it as a project.
- `skill enable`, `skill disable`, `skill pin`, `skill unpin`, `skill update` and `skill remove` only change the personal config. The links in a worktree change when `hearth sync` runs, so run it after any of them; until then a disabled or removed skill is still linked.
- Linked worktrees share the project's choices. `hearth sync` updates only the current worktree; `hearth sync --all` updates them all.
- `skill list`, `sync --check`, `project list`, `store list` and `store prune --dry-run` only read.
- If a command reports an unsupported `schema_version`, ask the user to update `hearth`.
