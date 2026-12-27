# merlin-mcp

An MCP server that lets Claude operate a running MerlinCI. It runs on your machine and calls `merlin-api`; the deployed services do not change.

## Set up with Claude Code

Set two variables in the shell you start Claude Code from. `MERLIN_API_URL` defaults to `http://localhost:8080`, and must use `https` for any other machine. Do not commit the token.

```sh
export MERLIN_API_URL=https://your-merlin-api.example.com
export MERLIN_API_TOKEN=...
claude
```

The repository's `.mcp.json` starts the server, and `.claude/skills/merlinci` tells Claude how to use it. Claude Code asks you to approve the server the first time. In PowerShell, set the variables with `$env:MERLIN_API_URL = "..."`.

Leave the tools that change something (`start_campaign`, `retry_campaign`, `decide`, `cancel_task`, `set_paused`) on "ask" in your permissions, so each call is yours to approve.

To use it from outside this repository, build it and register it once:

```sh
go build -o ~/bin/merlin-mcp ./cmd/merlin-mcp
claude mcp add --scope user merlinci -- ~/bin/merlin-mcp
```

## Tools

| Reads | Changes something |
|---|---|
| `status`, `list_campaigns`, `get_campaign`, `list_tasks`, `get_task`, `task_events`, `get_artifact`, `read_artifact` | `start_campaign`, `retry_campaign`, `decide`, `cancel_task`, `set_paused` |
