# GonzaGo

A 2-player Go board game — playable in the **browser** or as a **native desktop app**. Peer-to-peer gameplay via WebRTC, with a WebSocket signaling server deployed on Render with Neon PostgreSQL and Neon Auth.

> **Why Go?** Because puns aside, [Go](https://golang.org/) (the language, not just the ancient board game) is a perfect fit:
> fast compilation, native concurrency, single-binary output, and WebAssembly support out of the box.

---

## Play Now

Open **[gonzago.onrender.com/](https://gonzago.onrender.com/)** in any modern browser. No install required.

> **Note:** Hosted on Render's free tier — the server may take ~30 seconds to wake up on first visit.

---

## Architecture

```
┌──────────────────────────────────────────────────────────────┐
│                   gonzago.onrender.com                       │
│                                                              │
│   GET  /                    → serves gonzago.wasm + HTML    │
│   GET  /ws?token=<JWT>      → WebSocket signaling           │
│   GET  /health              → health check (UptimeRobot)    │
│   POST /api/auth/register   → register (Stack Auth)         │
│   POST /api/auth/login      → login (Stack Auth)            │
│   GET  /api/stats           → player stats (Neon DB)        │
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

The **Render server has three roles**:

1. **Static file host** — serves the compiled WebAssembly app (`gonzago.wasm`, `wasm_exec.js`, `index.html`) so any browser can run the game without installing anything.

2. **WebRTC signaling server** — relays SDP offers/answers and ICE candidates between players so they can establish a direct P2P connection. Once the WebRTC DataChannel is open, all game moves go directly between players — the server is no longer involved.

3. **REST API** — handles authentication via [Neon Auth (Stack Auth)](https://neon.tech/docs/auth) and persists game results to Neon PostgreSQL. Game stats available at `/api/stats`.

The **desktop client** and **web client** are the same Go code, compiled two ways:

| Target | Build command | Output |
|---|---|---|
| Desktop (Windows/macOS/Linux) | `go build ./cmd/client` | native binary (requires CGO + Fyne) |
| Web (WASM) | `GOOS=js GOARCH=wasm go build ./cmd/client` | `gonzago.wasm` (~40 MB) |

**Why Go WASM instead of a JS frontend?**

Go WASM is not a mainstream choice for web apps — for typical SaaS or web products, React/Vue/Svelte are the right tools, and for performance-critical WASM, Rust produces much smaller, faster binaries. But GonzaGo is a different case: the core game logic (Ko/Superko detection via Zobrist hashing, territory flood-fill, capture rules) is non-trivial and lives entirely in Go. Splitting into a Go backend + TypeScript frontend would mean either reimplementing all of that logic in TS, or routing every move through the server — adding latency and complexity to what is fundamentally a P2P game. A single codebase compiled to two targets (native binary for Fyne, WASM for the browser) is the simplest architecture that meets the requirements. The startup cost of loading the Go runtime (~40 MB) is acceptable for a game, where the player expects a loading screen anyway.

---

## Core Game Engine

- **[acityinohio/baduk](https://github.com/acityinohio/baduk)** — board state and capture logic
- **Ko / Superko detection** via Zobrist hashing (snapshot before/after each move)
- **Japanese scoring** with territory flood-fill
- **Automatic dead stone detection** via Benson's pass-alive algorithm — on double pass the engine identifies unconditionally dead groups and goes straight to the final result, no manual marking required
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

Copy `.env.example` to `.env` and fill in the Neon credentials to run with auth and DB locally. Without them the server starts in no-auth mode (WebSocket accepts all connections, games not saved).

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

The server and web client are deployed on [Render](https://render.com) (free web service tier) via Docker. `render.yaml` defines the service.

**Required environment variables** (set in Render dashboard → Environment):

| Variable | Description |
|---|---|
| `DATABASE_URL` | Neon connection string (`postgresql://...?sslmode=require`) |
| `NEON_AUTH_URL` | Neon Console → Auth → Auth URL |

The Dockerfile builds both the server binary and the WASM client in a single multi-stage build, then serves them from the same Alpine container.

Render's free tier spins down after inactivity. [UptimeRobot](https://uptimerobot.com) (free) is configured to ping `/health` every 5 minutes to prevent this.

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
│   ├── scoring/         # Territory flood-fill, Japanese scoring, Benson dead stone detection
│   ├── p2p/             # WebRTC DataChannel protocol
│   ├── signaling/       # WebSocket client (nhooyr.io/websocket — works in WASM)
│   ├── server/          # Signaling server logic (lobby, challenge/accept, SDP relay)
│   ├── auth/            # Stack Auth REST client (register, login, JWT validation)
│   ├── db/              # Neon PostgreSQL (users, games, stats — auto-migrates on startup)
│   └── ui/              # Fyne UI screens (login, register, menu, lobby, game board)
├── web/
│   └── index.html       # WASM loader page (gonzago.wasm + wasm_exec.js served alongside)
├── Dockerfile           # Multi-stage: builds server + WASM, serves from Alpine
├── render.yaml          # Render deployment config (free web service, Docker)
├── .env.example         # Environment variable template
├── go.mod
└── README.md
```
