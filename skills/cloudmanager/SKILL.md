---
name: cloudmanager
description: Inspect and reason about cloud inventory configured in CloudManager. Use CloudManager MCP read tools when available, or its CLI for profile and version workflows. Applies to AWS, GCP, Azure, and DigitalOcean contexts managed by CloudManager.
---

# CloudManager

Use CloudManager as the user's configured, provider-neutral view of cloud resources.

## Inventory

- If the `cloudmanager` MCP server is available, call `cloudmanager_list_contexts` first when the target account is unclear.
- Use `cloudmanager_list_resources` with a supported kind (`vms`, `disks`, `snapshots`, `firewalls`, `networks`, `subnets`, `clusters`, `databases`, or `storage`). It defaults to CloudManager's current context; pass `context` to target another configured context.
- Results are paginated: `count` is the total, `has_more` indicates more data, and the next `offset` is the previous `offset` plus the number of returned `items`.
- Treat returned inventory as a live provider read. Report the context and region so the user knows which account was queried.
- The MCP server is read-only. For a requested change, explain the intended operation and use CloudManager's interactive TUI or supported CLI workflow only after the user authorizes that specific change.
- Never ask the user to paste cloud credentials into chat. CloudManager uses the local provider authentication already configured on the machine.

## CLI

Use the installed `cloudmanager` executable for supported local commands:

- `cloudmanager --version` — show the installed version.
- `cloudmanager profile list` / `cloudmanager profile current` — inspect configured profile names and the selected profile.
- `cloudmanager tui` — open the interactive CloudManager interface.

Use `cloudmanager mcp` only as the MCP server process configured by the agent client; it speaks JSON-RPC on stdin/stdout and is not an interactive command.
