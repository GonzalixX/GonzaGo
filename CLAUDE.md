# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project: GonzaGo

A 2-player Go board game with WebRTC P2P connectivity and WebSocket signaling server. Native desktop GUI with fyne.

## Architecture Overview

**Two binaries:**
- `cmd/client` — fyne GUI app (native desktop)
- `cmd/server` — minimal WebSocket signaling server

**Core packages (build order):**
- `internal/gamestate/` — game engine: `GameBoard` (wraps `acityinohio/baduk`), Ko/Superko detection via Zobrist hashing, `Game` state machine (Playing→Scoring→Ended). **Does NOT import `scoring/`** to avoid circular imports.
- `internal/scoring/` — territory detection (flood-fill) and Japanese scoring. Imports `gamestate/`.
- `internal/p2p/` — WebRTC via pion/webrtc/v4, DataChannel game protocol
- `internal/signaling/` — WebSocket client for SDP/ICE relay
- `internal/server/` — WebSocket signaling server (room management, 4-word codes)
- `internal/ui/` — fyne UI screens

**Import graph (no cycles):**
```
cmd/client → ui → gamestate, p2p, signaling
cmd/server → server
scoring → gamestate
gamestate → baduk (external)
```

**Circular import prevention:** `gamestate.Game` does NOT call `scoring.CalculateJapanese` directly. After `AcceptScore()` returns `finished=true`, the caller (CLI or UI) computes the score via `scoring.CalculateJapanese(g.Board, g.DeadStones, g.Config.Komi)` and may store it in `g.Result`.

**Baduk integration notes:**
- `acityinohio/baduk` coordinates are **0-indexed** (0 to Size-1), despite what the docs say
- `baduk.Board.Grid[y][x]` — Y is row, X is column
- Baduk handles captures automatically but does NOT count prisoners, detect Ko, or prevent suicide
- `GameBoard.PlaceStone` detects suicude and Ko by snapshotting the board before/after each move
- Zobrist hash is computed with full board scan O(n²) = 361 ops max for 19×19 — acceptable

## Setup (first time)

**Prerequisites:**
- Go 1.22+ from https://go.dev/dl/ (Windows MSI installer)
- MinGW-w64 / TDM-GCC with `CGO_ENABLED=1` (only needed for fyne/cmd/client)
- Verify: `go version` and `gcc --version`

**Initialize dependencies:**
```powershell
cd C:\Users\gonza\Documents\Proyectos\go\GonzaGo
go get github.com/acityinohio/baduk@latest
go mod tidy
```

## Build & Test

**Phase 1 — Core engine tests (no CGO needed):**
```powershell
go test ./internal/gamestate/... -v
go test ./internal/scoring/... -v
```

**Phase 2 — CLI game:**
```powershell
go run ./cmd/game-cli
```

**Phase 3 — Signaling server:**
```powershell
go run ./cmd/server
```

**Phase 4 — Full GUI app (requires CGO + MinGW):**
```powershell
$env:CGO_ENABLED=1
go run ./cmd/client
```

## Key Design Decisions

1. **baduk for capture logic** — avoids reimplementing group capture; we add Ko/Superko on top
2. **Snapshot-based Ko detection** — before each move, snapshot board state; after placing, compute Zobrist hash and compare with history. Undo by restoring snapshot if Ko/Superko/suicide detected.
3. **Lockstep P2P sync** — both clients run identical deterministic game engine; each sends only their own moves over DataChannel
4. **Scoring is external to Game** — `gamestate.Game` manages phases/turns, `scoring.CalculateJapanese` computes the score. Caller wires them together.
5. **Territory via flood-fill** — for each connected empty region, if bordered by only one color → belongs to that color; both colors → contested (dame)

## Common Pitfalls

- **Baduk is 0-indexed** — `SetB(0,0)` is valid (top-left corner), not `SetB(1,1)`
- **Suicide vs. Ko** — after `SetB/W`, if the placed stone is now Empty, it was suicided. If the new Zobrist hash matches history, it's Ko.
- **Dead stone marking is cooperative** — both players send `dead_mark` messages; both sides toggle the same `map[Point]bool`. Two toggles on the same point = unmark.
- **`game.Game` is not goroutine-safe** — all mutations must come from a single goroutine (game loop in UI)
- **Territory map includes dead stone cells** — `TerritoryMap` treats `deadStones` entries as empty for flood-fill purposes
