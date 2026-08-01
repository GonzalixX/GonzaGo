# GonzaGo

A 2-player Go board game, playable in the browser or as a native desktop app. Gameplay runs peer-to-peer over WebRTC; a small WebSocket server on Render handles matchmaking, auth, and stats (Neon PostgreSQL + Neon Auth).

> **Why Go?** Puns aside, [Go](https://golang.org/) fits well here: fast compilation, native concurrency, single-binary output, and WebAssembly support built in.

---

## Play Now

Open **[gonzago.onrender.com](https://gonzago.onrender.com/)** in any modern browser. No install required.

Hosted on Render's free tier, so the server can take up to 30 seconds to wake up on the first visit.

---

## Architecture

```
┌──────────────────────────────────────────────────────────────┐
│                   gonzago.onrender.com                       │
│                                                              │
│   GET  /                    serves gonzago.wasm + HTML      │
│   GET  /ws?token=<JWT>      WebSocket signaling              │
│   GET  /health              health check (UptimeRobot)      │
│   POST /api/auth/register   register (Stack Auth)           │
│   POST /api/auth/login      login (Stack Auth)              │
│   GET  /api/stats           player stats (Neon DB)          │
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

The server has three jobs:

1. **Static file host.** Serves the compiled WebAssembly app (`gonzago.wasm`, `wasm_exec.js`, `index.html`) so any browser can run the game with no install.
2. **WebRTC signaling.** Relays SDP offers/answers and ICE candidates so two players can open a direct P2P connection. Once the DataChannel is open, moves go straight between players and the server is no longer involved.
3. **REST API.** Handles auth through [Neon Auth (Stack Auth)](https://neon.tech/docs/auth) and saves finished games to Neon PostgreSQL. Stats live at `/api/stats`.

The desktop and web clients are the same Go code, compiled two ways:

| Target | Build command | Output |
|---|---|---|
| Desktop (Windows/macOS/Linux) | `go build ./cmd/client` | native binary (requires CGO + Fyne) |
| Web (WASM) | `GOOS=js GOARCH=wasm go build ./cmd/client` | `gonzago.wasm` (~40 MB) |

**Why Go WASM instead of a JS frontend?** For a typical web product, React or similar would be the obvious choice, and for a WASM-heavy app Rust would produce a smaller binary. GonzaGo doesn't fit either case cleanly: the core rules (Ko/Superko via Zobrist hashing, territory flood-fill, capture logic) are non-trivial and live entirely in Go. Splitting into a Go backend and a JS frontend would mean reimplementing that logic in TypeScript, or routing every move through the server and adding latency to what's meant to be a P2P game. Compiling one codebase to two targets (native binary and WASM) avoids both problems. The ~40 MB runtime download is a one-time cost the player pays behind a loading screen, same as any other game.

---

## Core Game Engine

- [acityinohio/baduk](https://github.com/acityinohio/baduk) for board state and capture logic
- Ko/Superko detection via Zobrist hashing (snapshot before and after each move)
- Japanese scoring with territory flood-fill
- Automatic dead stone detection via Benson's pass-alive algorithm. On double pass the engine identifies unconditionally dead groups on its own and goes straight to the final result, no manual marking
- Lockstep P2P sync: both clients run the same deterministic engine, each sending only its own moves

---

## Requirements

To run the web client: just a browser (Chrome, Firefox, Edge, Safari).

To build the desktop client:
- Go 1.22+ ([download](https://go.dev/dl/))
- GCC or MinGW-w64 with `CGO_ENABLED=1` (Fyne needs CGO)

To build the server or run tests: Go 1.22+, no CGO needed.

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

The server reads `WEB_DIR` (defaults to `./web`) for static files and listens on `/ws` for signaling.

### Desktop client (local dev)

```powershell
$env:SERVER_URL = "ws://localhost:8080/ws"
$env:CGO_ENABLED = 1
go run ./cmd/client
```

Copy `.env.example` to `.env` and fill in the Neon credentials to run with auth and DB locally. Without them the server starts in no-auth mode: the WebSocket accepts all connections and games aren't saved.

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

# WASM client (no CGO, built automatically by Dockerfile)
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

The server and web client run on [Render](https://render.com) (free web service tier) via Docker. `render.yaml` defines the service.

Required environment variables (set in Render dashboard → Environment):

| Variable | Description |
|---|---|
| `DATABASE_URL` | Neon connection string (`postgresql://...?sslmode=require`) |
| `NEON_AUTH_URL` | Neon Console → Auth → Auth URL |

The Dockerfile builds both the server binary and the WASM client in one multi-stage build, then serves them from the same Alpine container.

Render's free tier spins down after inactivity. [UptimeRobot](https://uptimerobot.com) (free) pings `/health` every 5 minutes to keep it awake.

---

## File Structure

```
GonzaGo/
├── cmd/
│   ├── client/          Desktop + WASM client entry points
│   │   ├── main.go      Desktop entry point (//go:build !js)
│   │   ├── main_js.go   WASM entry point (//go:build js), URL derived from window.location
│   │   └── bundled.go   Embedded assets (app icon)
│   ├── server/          Signaling server entry point
│   └── game-cli/        CLI game for engine testing
├── internal/
│   ├── gamestate/       Core game engine (board, Ko detection, game state machine)
│   ├── scoring/         Territory flood-fill, Japanese scoring, Benson dead stone detection
│   ├── p2p/             WebRTC DataChannel protocol
│   ├── signaling/       WebSocket client (nhooyr.io/websocket, works in WASM)
│   ├── server/          Signaling server logic (lobby, challenge/accept, SDP relay)
│   ├── auth/            Stack Auth REST client (register, login, JWT validation)
│   ├── db/              Neon PostgreSQL (users, games, stats, auto-migrates on startup)
│   └── ui/              Fyne UI screens (login, register, menu, lobby, game board)
├── web/
│   └── index.html       WASM loader page (gonzago.wasm + wasm_exec.js served alongside)
├── Dockerfile           Multi-stage: builds server + WASM, serves from Alpine
├── render.yaml          Render deployment config (free web service, Docker)
├── .env.example         Environment variable template
├── go.mod
└── README.md
```
