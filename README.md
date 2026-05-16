# GonzaGo

A 2-player Go board game — playable in the **browser** or as a **native desktop app**. Peer-to-peer gameplay via WebRTC, with a WebSocket signaling server deployed on Fly.io.

> **Why Go?** Because puns aside, [Go](https://golang.org/) (the language, not just the ancient board game) is a perfect fit:
> fast compilation, native concurrency, single-binary output, and WebAssembly support out of the box.

---

## Play Now

Open **[gonzago.fly.dev](https://gonzago.fly.dev)** in any modern browser. No install required.

---

## Architecture

```
┌──────────────────────────────────────────────────────────────┐
│                      gonzago.fly.dev                         │
│                                                              │
│   GET /           → serves gonzago.wasm + index.html        │
│   GET /ws         → WebSocket signaling (SDP/ICE relay)     │
│   GET /health     → health check                            │
└──────────────────────────────────────────────────────────────┘
         ▲                          ▲
         │ WebSocket (signaling)    │ WebSocket (signaling)
         │                          │
┌────────┴───────┐        ┌─────────┴──────────┐
│  Web client    │        │  Desktop client    │
│  (browser)     │        │  (native exe)      │
│  WASM via      │        │  Fyne GUI          │
│  gonzago.wasm  │        │  cmd/client        │
└────────────────┘        └────────────────────┘
         │                          │
         └──────────────────────────┘
               WebRTC P2P (DataChannel)
               direct connection, no server
```

The **Fly.io server has two roles**:

1. **Static file host** — serves the compiled WebAssembly app (`gonzago.wasm`, `wasm_exec.js`, `index.html`) so any browser can run the game without installing anything.

2. **WebRTC signaling server** — relays SDP offers/answers and ICE candidates between players so they can establish a direct P2P connection. Once the WebRTC DataChannel is open, all game moves go directly between players — the server is no longer involved.

The **desktop client** and **web client** are the same Go code, compiled two ways:

| Target | Build command | Output |
|---|---|---|
| Desktop (Windows/macOS/Linux) | `go build ./cmd/client` | native binary (requires CGO + Fyne) |
| Web (WASM) | `GOOS=js GOARCH=wasm go build ./cmd/client` | `gonzago.wasm` (~40 MB) |

---

## Core Game Engine

- **[acityinohio/baduk](https://github.com/acityinohio/baduk)** — board state and capture logic
- **Ko / Superko detection** via Zobrist hashing (snapshot before/after each move)
- **Japanese scoring** with territory flood-fill
- **Lockstep P2P sync** — both clients run the same deterministic game engine; each only sends their own moves

---

## Requirements

To run the **web client**: just a browser — Chrome, Firefox, Edge, or Safari.

To build the **desktop client**:
- Go 1.22+ — [Download](https://go.dev/dl/)
- GCC / MinGW-w64 with `CGO_ENABLED=1` (Fyne requires CGO)

To build the **server** or run tests:
- Go 1.22+ (no CGO needed)

---

## Development Setup

### Run everything locally

```powershell
# 1. Build the WASM client
$env:GOOS="js"; $env:GOARCH="wasm"
go build -o web/gonzago.wasm ./cmd/client
$env:GOOS=""; $env:GOARCH=""

# Copy the Go WASM runtime (path may vary by Go version)
$goroot = go env GOROOT
Copy-Item "$goroot\lib\wasm\wasm_exec.js" web\

# 2. Start the server (serves both /ws and static files from ./web)
go run ./cmd/server

# 3. Open http://localhost:8080 in your browser
```

The server reads `WEB_DIR` (defaults to `./web`) for static files and `/ws` for signaling.

### Desktop client (local dev)

```powershell
# Connect to local server
$env:SERVER_URL = "ws://localhost:8080/ws"
$env:CGO_ENABLED = 1
go run ./cmd/client
```

### CLI game (engine testing, no GUI)

```powershell
go run ./cmd/game-cli
```

---

## Building for Distribution

```powershell
# Desktop client (requires CGO)
$env:CGO_ENABLED=1
go build -o dist/client.exe ./cmd/client

# Server (no CGO)
go build -o dist/server.exe ./cmd/server

# WASM client (no CGO — built automatically by Dockerfile)
$env:GOOS="js"; $env:GOARCH="wasm"
go build -ldflags="-s -w" -o web/gonzago.wasm ./cmd/client
```

---

## Testing

```powershell
# Core engine, scoring, server (no CGO needed)
go test ./internal/gamestate/... ./internal/scoring/... ./internal/server/... -v

# UI package build check (requires CGO)
$env:CGO_ENABLED=1
go build ./internal/ui/...
```

---

## Deployment

The server and web client are deployed together on [Fly.io](https://fly.io) via Docker:

```bash
fly deploy     # builds server + WASM in Docker, deploys to gonzago.fly.dev
fly logs       # tail logs
fly status     # check machine health
```

The Dockerfile builds both the server binary and the WASM client in a single multi-stage build, then serves them from the same Alpine container.

---

## File Structure

```
GonzaGo/
├── cmd/
│   ├── client/          # Desktop + WASM client entry points
│   │   ├── main.go      # Desktop entry point (//go:build !js)
│   │   ├── main_js.go   # WASM entry point (//go:build js) — URL from window.location
│   │   └── bundled.go   # Embedded assets (app icon)
│   ├── server/          # Signaling server entry point
│   └── game-cli/        # CLI game for engine testing
├── internal/
│   ├── gamestate/       # Core game engine (board, Ko detection, game state machine)
│   ├── scoring/         # Territory flood-fill and Japanese scoring
│   ├── p2p/             # WebRTC DataChannel protocol
│   ├── signaling/       # WebSocket client (nhooyr.io/websocket — works in WASM)
│   ├── server/          # Signaling server logic (lobby, challenge/accept, SDP relay)
│   └── ui/              # Fyne UI screens (lobby, game board, scoring)
├── web/
│   └── index.html       # WASM loader page (gonzago.wasm + wasm_exec.js served alongside)
├── Dockerfile           # Multi-stage: builds server + WASM, serves from Alpine
├── fly.toml             # Fly.io config (Madrid region, 256 MB)
├── go.mod
└── README.md
```
