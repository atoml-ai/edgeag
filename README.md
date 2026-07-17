# edgeag

Edge agent client for centag - handles user requests, LLM interactions, and tool execution.

## Overview

edgeag is a lightweight AI coding assistant that works as a client for the centag proxy server. It provides:

- **Agent Loop**: Multi-turn reasoning with tool execution
- **LLM Integration**: Connects to centag's standard OpenAI-compatible API
- **Local Tools**: Execute bash, read/write files, search code
- **TUI Interface**: Rich terminal UI for interactive coding sessions
- **HTTP API**: RESTful API for web frontend integration

## Architecture

```
┌─────────────────┐     HTTP /v1/chat/completions     ┌──────────────────┐
│     edgeag      │ ─────────────────────────────────▶│     centag       │
│  (端口 20070)   │ ◀─────────────────────────────────│   (端口 20060)   │
│                 │            LLM 响应                │                  │
│  - Agent Loop   │                                   │  - 标准OpenAI接口 │
│  - 工具执行     │                                   │  - 后端代理      │
│  - SSE 事件流   │                                   │  - 流水线/缓存   │
└─────────────────┘                                   └──────────────────┘
```

## Directory Structure

```
edgeag/
├── cmd/
│   ├── edgeag/main.go       # HTTP server entry point (port 20070)
│   └── tui/                 # Terminal UI client
│       ├── main.go
│       ├── client.go
│       └── logger.go
├── internal/
│   ├── codingagent/         # Agent Loop engine (multi-turn + tool calls)
│   ├── tools/               # Tool implementations (bash/read/write/search)
│   ├── workspace/           # Workspace management (scan, git info)
│   ├── storage/             # SQLite persistence (sessions, messages)
│   ├── config/              # Configuration management
│   ├── extensions/          # Extension system
│   ├── skills/              # Skills system (SKILL.md parsing)
│   ├── handler/             # HTTP handlers (SSE events, permissions)
│   └── toolExecutor/        # Tool execution infrastructure
├── go.mod
├── go.sum
├── Makefile
└── README.md
```

## Quick Start

### 1. Start centag Server

```bash
# Start centag proxy server (default port 20060)
./bin/server/centag
```

### 2. Start edgeag

```bash
# Clone and build
git clone git@github.com:atoml-ai/edgeag.git
cd edgeag
go build -o bin/edgeag ./cmd/edgeag

# Run with default settings
./bin/edgeag
# Listens on 20070, connects to http://127.0.0.1:20060
```

### 3. TUI Mode (Terminal Client)

```bash
# Run TUI directly
go run ./cmd/tui -workspace /path/to/project

# Connect to remote server
go run ./cmd/tui -server http://192.168.1.100:20070
```

## Configuration

Configuration file: `~/.edgeag/config.yaml` (auto-generated on first run)

```yaml
centag:
  url: http://127.0.0.1:20060
agent:
  default_model: gpt-4
  max_turns: 30
tools:
  execution_mode: sequential
compaction:
  enabled: true
  max_tokens: 128000
```

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `CENTAG_URL` | `http://127.0.0.1:20060` | centag server URL |
| `EDGEAG_PORT` | `20070` | HTTP server port |
| `EDGEAG_MODE` | `release` | gin mode (debug/release) |

## API

| Method | Path | Description |
|--------|------|-------------|
| GET | `/healthz` | Health check |
| POST | `/api/v1/sessions` | Create session |
| GET | `/api/v1/sessions` | List sessions |
| GET | `/api/v1/sessions/:id/messages` | Get session messages |
| DELETE | `/api/v1/sessions/:id` | Delete session |
| POST | `/api/v1/prompt` | Send prompt (async) |
| GET | `/api/v1/events/:id` | SSE event stream |
| POST | `/api/v1/sessions/:id/confirm` | Tool permission confirm |
| GET | `/api/v1/config` | Get config |
| PUT | `/api/v1/config` | Update config |

## TUI Commands

| Command | Description |
|---------|-------------|
| `start` | Create session and begin |
| `/help` | Show help |
| `/start` | New session |
| `/new` | Reset session |
| `/clear` | Clear screen |
| `/workspace <path>` | Switch workspace |
| `/model <name>` | Switch model |
| `/quit` | Exit |
| `y/n/a` | Permission: y=allow, n=deny, a=always allow |
| `Esc/Ctrl+C` | Disconnect/exit |

## Development

```bash
# Run tests
go test ./...

# Build for current platform
go build -o bin/edgeag ./cmd/edgeag

# Build for Linux
GOOS=linux GOARCH=amd64 go build -o bin/edgeag-linux ./cmd/edgeag
```

## Relationship with centag

- **centag**: Standard OpenAI-compatible proxy server, provides `/v1/chat/completions` API
- **edgeag**: Lightweight client that consumes centag's capabilities via standard HTTP API

Both components communicate only through standard HTTP protocols - no code coupling.

## License

See [LICENSE](LICENSE) for details.
