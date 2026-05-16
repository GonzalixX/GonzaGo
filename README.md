# GonzaGo

A 2-player Go board game with peer-to-peer connectivity (WebRTC) and WebSocket signaling server. Native desktop GUI built with Fyne.

> **Why Go?** Because puns aside, [Go](https://golang.org/) (the language, not just the ancient Chinese board game) is a perfect fit for this project:
> - **Fast compilation & low overhead** — single binary, no runtime dependencies
> - **Native concurrency** — goroutines make P2P signaling and real-time game sync effortless
> - **Cross-platform** — compile once to Windows, macOS, and Linux
> - **Simple toolchain** — no package manager drama, no version hell
> - **C interop** — seamless integration with Fyne (a native UI framework)

---

## Architecture

**Two binaries:**
- `cmd/client` — native desktop GUI using Fyne
- `cmd/server` — lightweight WebSocket signaling server for SDP/ICE relay

**Core game engine:**
- Baduk library for board state & capture logic
- Ko/Superko detection via Zobrist hashing
- Japanese scoring with territory flood-fill
- Lockstep P2P sync (both clients run identical deterministic game state)

---

## Requirements

- **Go 1.22+** — [Download](https://go.dev/dl/)
- **GCC/MinGW-w64** with `CGO_ENABLED=1` (required for Fyne client compilation)

---

## Running (End User)

The signaling server runs on fly.io at `wss://gonzago-server.fly.dev/ws`. Each player launches the client — no server setup needed:

```powershell
$env:SERVER_URL = "wss://gonzago-server.fly.dev/ws"
go run ./cmd/client
```

Each player enters their name, sees the live lobby of connected players, and challenges someone to a game. No room codes — just click **Retar** next to any waiting player.

**Compiled executables:**  
If you have pre-built `.exe` files in the `dist/` folder, run them directly without `go run`:

```powershell
.\dist\client.exe
.\dist\server.exe
```

This is faster than `go run` and doesn't require Go installed on your machine.

---

## Building Executables

To compile standalone `.exe` files for distribution:

```powershell
# Client (requires CGO)
$env:CGO_ENABLED=1
go build -o dist/client.exe ./cmd/client

# Server (no CGO needed)
go build -o dist/server.exe ./cmd/server

# CLI game (for engine testing, no CGO needed)
go build -o dist/game-cli.exe ./cmd/game-cli
```

After building, run them directly from the `dist/` folder without needing Go installed.

---

## Development Setup

### 1. Signaling Server (localhost)

```powershell
go run ./cmd/server
```

Listens on `:8080` by default.

### 2. Client (multiple instances)

Open as many terminal windows as you need and run:

```powershell
go run ./cmd/client
```

By default the client connects to `ws://localhost:8080/ws`. Override with:

```powershell
$env:SERVER_URL = "ws://localhost:8080/ws"
go run ./cmd/client
```

Each client shows the **lobby** — a live list of connected players. Challenge any waiting player to start a game.

### 3. CLI Game (quick engine testing, no GUI)

```powershell
go run ./cmd/game-cli
```

---

## Testing

Run all non-CGO tests (server, game engine, scoring):

```powershell
go test ./internal/server/... ./internal/gamestate/... ./internal/scoring/... -v
```

The `internal/ui/` package requires CGO (Fyne) — build it separately:

```powershell
$env:CGO_ENABLED=1
go build ./internal/ui/...
```

---

## Project Language Policy

**All documentation, comments, and code are written in English.** This ensures clarity and consistency across the project.

---

## File Structure

```
GonzaGo/
├── cmd/
│   ├── client/      # Desktop GUI app (Fyne)
│   ├── server/      # WebSocket signaling server
│   └── game-cli/    # CLI game for testing
├── internal/
│   ├── gamestate/   # Core game engine
│   ├── scoring/     # Territory detection & Japanese scoring
│   ├── p2p/         # WebRTC DataChannel sync
│   ├── signaling/   # WebSocket client
│   ├── server/      # Signaling server logic
│   └── ui/          # Fyne UI components
├── go.mod
├── go.sum
└── README.md
```
