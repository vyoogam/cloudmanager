# Agent integration

CloudManager provides a local, read-only MCP server and a companion Skill for
coding agents. MCP calls CloudManager's Go provider layer directly and uses the
same local configuration and provider authentication as the TUI. It does not
send credentials to a hosted service.

## MCP server

Build/install CloudManager, then configure an agent to run `cloudmanager mcp`.
The server uses MCP stdio; the agent owns the process lifetime and communicates
with it over stdin/stdout.

Available tools:

- `cloudmanager_list_contexts` returns configured context names, provider,
  account identifiers, region, and current-context status. Credential metadata
  is excluded.
- `cloudmanager_list_resources` reads one context's inventory. Supported kinds
  are `vms`, `disks`, `snapshots`, `firewalls`, `networks`, `subnets`,
  `clusters`, `databases`, and `storage`. `context` is optional and defaults to
  the selected CloudManager context. Results are paginated (default 100, maximum
  500 per call); use `offset` to fetch the next page. `count` is the total number
  of matching resources, and `has_more` indicates another page is available.

Inventory calls make live provider reads and can take several seconds. Provider
coverage depends on the selected backend and configured context. The server
does not expose resource mutations, SSH, or credential values.

### Claude Code

Add this to the project's `.mcp.json` (replace the command with an absolute path
if `cloudmanager` is not on the agent's PATH):

```json
{
  "mcpServers": {
    "cloudmanager": {
      "command": "cloudmanager",
      "args": ["mcp"]
    }
  }
}
```

### Codex

Add this server to `~/.codex/config.toml`:

```toml
[mcp_servers.cloudmanager]
command = "cloudmanager"
args = ["mcp"]
```

## Skill

The portable Skill lives at `skills/cloudmanager/SKILL.md`. To make it
discoverable in a repository, install it in the agent's normal skill directory
or link that file from the client's skill directory. For project-scoped use,
Claude Code reads `.claude/skills/cloudmanager/SKILL.md`; Codex reads
`.agents/skills/cloudmanager/SKILL.md`. This repository includes the Claude Code
project skill link. To install the skill globally, copy `skills/cloudmanager`
into `~/.claude/skills/` for Claude Code or `~/.codex/skills/` for Codex. The MCP
server is useful without the Skill, and the Skill remains useful when an agent
only needs CloudManager's existing CLI workflows.
