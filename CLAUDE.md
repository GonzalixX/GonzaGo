# CLAUDE.md

## Behavioral Guidelines

### 1. Think Before Coding

**Don't assume. Don't hide confusion. Surface tradeoffs.**

Before implementing:
- State your assumptions explicitly. If uncertain, ask.
- If multiple interpretations exist, present them — don't pick silently.
- If a simpler approach exists, say so. Push back when warranted.
- If something is unclear, stop. Name what's confusing. Ask.

### 2. Simplicity First

**Minimum code that solves the problem. Nothing speculative.**

- No features beyond what was asked.
- No abstractions for single-use code.
- No "flexibility" or "configurability" that wasn't requested.
- No error handling for impossible scenarios.
- If you write 200 lines and it could be 50, rewrite it.

Ask yourself: "Would a senior engineer say this is overcomplicated?" If yes, simplify.

### 3. Surgical Changes

**Touch only what you must. Clean up only your own mess.**

When editing existing code:
- Don't "improve" adjacent code, comments, or formatting.
- Don't refactor things that aren't broken.
- Match existing style, even if you'd do it differently.
- If you notice unrelated dead code, mention it — don't delete it.

When your changes create orphans:
- Remove imports/variables/functions that YOUR changes made unused.
- Don't remove pre-existing dead code unless asked.

### 4. Goal-Driven Execution

**Define success criteria. Loop until verified.**

Transform tasks into verifiable goals:
- "Add validation" → "Write tests for invalid inputs, then make them pass"
- "Fix the bug" → "Write a test that reproduces it, then make it pass"
- "Refactor X" → "Ensure tests pass before and after"

For multi-step tasks, state a brief plan:
```
1. [Step] → verify: [check]
2. [Step] → verify: [check]
3. [Step] → verify: [check]
```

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
