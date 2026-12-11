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

A 2-player Go board game — playable in the browser (WebAssembly) or as a native desktop app (Fyne). WebRTC P2P gameplay with a WebSocket signaling server deployed on Render (free tier) with Neon PostgreSQL and Neon Auth (Better Auth).

Live at: **https://gonzago.onrender.com**

## Architecture Overview

**Clients (same codebase, two build targets):**
- `cmd/client` + `//go:build !js` → native desktop binary (Fyne, requires CGO)
- `cmd/client` + `//go:build js` → WebAssembly binary served from the server

**Server (`cmd/server`) has three roles:**
1. **Static file host** — serves `gonzago.wasm`, `wasm_exec.js`, `index.html` from `WEB_DIR` (default `./web`)
2. **WebRTC signaling** — relays SDP offers/answers and ICE candidates at `/ws` so players can establish P2P connections
3. **REST API** — auth (`/api/auth/register`, `/api/auth/login`) and stats (`/api/stats`)

Once the WebRTC DataChannel opens, all game moves go P2P — the server is not involved.

**Auth flow:** the client (HTML form for web, Fyne screens for desktop) calls `/api/auth/register` or `/api/auth/login` → server calls the Neon Auth REST API → returns a session token. The token is held in memory (never persisted to disk). WebSocket connect: `GET /ws?token=<session>`. Server validates the token on connect (SQL lookup in `neon_auth.session`) and stores `userID` and the account name in the player record; the lobby shows the account name, not a client-chosen one.

**Game persistence:** When a game ends the client sends a `game_over` WebSocket message with winner color and scores. The server reads the UserIDs of both players (set at session validation time) and writes a row to the `games` table. `unpairIfPlaying()` ensures only one write per game even if both players send `game_over` simultaneously.

**Core packages (build order):**
- `internal/gamestate/` — game engine: `GameBoard` (own capture/suicide logic via flood-fill), Ko/Superko detection via Zobrist hashing, `Game` state machine (Playing→Scoring→Ended). **Does NOT import `scoring/`** to avoid circular imports.
- `internal/katago/` — KataGo ownership network (model version 8, b6c96) in pure Go: model parsing/compact format, V7 input features with ladder search, deterministic forward pass. No project imports.
- `internal/scoring/` — territory detection (flood-fill), Japanese scoring, and automatic dead stone detection: `NetDeadStones` (KataGo network) and the fallback `DeadStones` (Benson pass-alive + enclosure heuristic). Imports `gamestate/` and `katago/`.
- `internal/p2p/` — WebRTC via pion/webrtc/v4, DataChannel game protocol
- `internal/signaling/` — WebSocket client using `nhooyr.io/websocket` (works in both native and WASM — detects environment automatically)
- `internal/server/` — WebSocket signaling server (player lobby, challenge/accept flow, SDP/ICE relay)
- `internal/auth/` — Neon Auth REST client (register, login, forgot/reset password). Server-side only.
- `internal/db/` — Neon PostgreSQL connection and queries (`database/sql` + `lib/pq`). Auto-migrates on startup.
- `internal/ui/` — Fyne UI screens (login, register, menu, lobby, game)

**Import graph (no cycles):**
```
cmd/client → ui → gamestate, p2p, signaling
cmd/server → server, auth, db
scoring → gamestate, katago
ui → scoring, katago (model download in ui/netmodel.go)
gamestate → (stdlib only)
```

**WASM entry point (`cmd/client/main_js.go`):** derives the WebSocket URL from `window.location` so the same binary works on localhost and in production without configuration.

**WebSocket library:** `nhooyr.io/websocket` replaces `gorilla/websocket` in the signaling client because gorilla doesn't compile to WASM. The server still uses gorilla (server-side, no WASM needed). Both speak standard WebSocket protocol — compatible.

**Circular import prevention:** `gamestate.Game` does NOT call `scoring.CalculateJapanese` or `scoring.DeadStones` directly. On double pass the UI calls `NetDeadStones` (or the `DeadStones` fallback, see design decision 5), populates `g.DeadStones`, then calls `AcceptScore` for both colors (which sets `PhaseEnded`). `CalculateJapanese` is then called to compute the final result.

**Board notes:**
- Coordinates are **0-indexed** (0 to Size-1); the grid is row-major (`grid[y*size+x]`)
- `GameBoard.PlaceStone` rejects off-board points, removes opponent chains left without liberties, rejects suicide, and checks Ko/Superko — reverting to a snapshot on any illegal move
- Zobrist hash is computed with full board scan O(n²) = 361 ops max for 19×19 — acceptable
- The engine used to wrap `acityinohio/baduk`; it was replaced because it leaked goroutines on every capture check

## Setup (first time)

**Prerequisites:**
- Go 1.24+ from https://go.dev/dl/
- MinGW-w64 / TDM-GCC with `CGO_ENABLED=1` (only needed for fyne/cmd/client)
- Verify: `go version` and `gcc --version`

**Initialize dependencies:**
```powershell
go mod download
```

## Build & Test

**Phase 1 — Core engine tests (no CGO needed):**
```powershell
go test ./internal/gamestate/... -v
go test ./internal/scoring/... -v
go test ./internal/server/... -v
```

**Phase 2 — CLI game:**
```powershell
go run ./cmd/game-cli
```

**Phase 3 — Server + web client (local dev):**
```powershell
# Build WASM first (repeat this after any change to cmd/client or internal/ui)
$env:GOOS="js"; $env:GOARCH="wasm"
go build -o web/gonzago.wasm ./cmd/client
$env:GOOS=""; $env:GOARCH=""
$goroot = go env GOROOT
Copy-Item "$goroot\lib\wasm\wasm_exec.js" web\   # Go 1.21+ path

# Run server (serves /ws + static files from ./web)
go run ./cmd/server
# → open http://localhost:8080
```

**Phase 4 — Desktop client (requires CGO + MinGW):**
```powershell
$env:CGO_ENABLED=1
go run ./cmd/client
```

## Key Design Decisions

1. **In-package capture logic** — a flood-fill over the placed stone's neighbours; Ko/Superko on top
2. **Snapshot-based Ko detection** — before each move, snapshot board state; after placing, compute Zobrist hash and compare with history. Undo by restoring snapshot if Ko/Superko/suicide detected.
3. **Lockstep P2P sync** — both clients run identical deterministic game engine; each sends only their own moves over DataChannel
4. **Scoring is external to Game** — `gamestate.Game` manages phases/turns, `scoring.CalculateJapanese` computes the score. Caller wires them together.
5. **Automatic dead stone detection with a neural network in the client** — on double pass, `autoFinalize` runs one forward pass of KataGo's b6c96 network (`scoring.NetDeadStones`): a chain is dead when its mean ownership logit, from its own point of view, is below 0. The model (`web/models/b6c96-ownership.bin`, CC0, 2 MB, trunk + ownership head with float16 weights) is a static file served by the server and downloaded by the client when the first game starts (`App.preloadNetModel`). It never runs on the server. Every `MsgPass` carries the sender's loaded scorer ID (`GameMessage.Scorer`, the model path). The network is used only if both final passes name the same model, otherwise both clients use `scoring.DeadStones` (Benson + enclosure heuristic), so they always pick the same method. Local games use the network whenever it is loaded. Benchmark on 2,324 KGS games: 87.8% exact score / 98.7% correct winner (network) vs 64.5% / 87.1% (heuristic). See `docs/dead-stones.md`. `PhaseScoring` is transparent to the user: the game goes directly to `PhaseEnded`, with no manual marking and no accept/reject flow.
6. **Territory via flood-fill** — for each connected empty region, if bordered by only one color → belongs to that color; both colors → contested (dame)
6. **Lobby-based matchmaking** — players register with a name, see live list of connected players, challenge others. No room codes. Server routes SDP/ICE by `PartnerID` (set when both players accept a challenge).
7. **sigDone channel pattern** — `doWebRTCHandshake` uses a `sigDone chan struct{}` closed when the DataChannel opens, to cleanly stop all signaling-read goroutines before the game goroutines take over the peer connection.
8. **sc kept open during game** — the signaling `*Client` is not closed after WebRTC connects; the game screen holds it to send `game_over` when the match ends, then `ShowLobby` reuses the same connection. While the game runs, `GameScreen.sigLoop` is the only reader of `sc.Recv()` (handles `opponent_left`, keeps the latest `lobby_update`); it is stopped (`stopSigLoop`) before `ShowLobby` starts its own reader.
9. **Disconnects and timeouts** — `p2p.Peer.Done()` closes when the PeerConnection fails/closes or the DataChannel closes; the game screen then ends the game ("left the game") and sends `game_over` without a winner, which frees both players without saving a result. The WebRTC handshake gives up after `handshakeTimeout` (30s) or on ICE failure. There is no TURN server, so some NATs never connect.
10. **Trusted results** — the server stores whatever the first `game_over` says. This is deliberate for a small app among friends; `Hub.handleGameOver` documents how to harden it if needed.

## Common Pitfalls

- **Never trust peer messages** — `handleNetMsg` drops messages failing `GameMessage.Valid()`, and `PlaceStone` returns `ErrOutOfBounds` for off-board points. Keep both checks when adding message types.
- **Dead-stone detection must stay deterministic** — both clients compute it independently. Never let map iteration order decide which stones die (`weakestDeadRegion` picks by size, ties by board scan order).
- **Network inference must stay bit-identical across platforms** — in `internal/katago`, round every product explicitly (`s += float32(w * a)`) so Go cannot fuse it into an FMA (it does on arm64), keep accumulation order fixed, and don't use `math.Exp`/`Tanh` (assembly differs per architecture; judge on logits). `TestDeterministic` pins the output hash and CI runs it under WASM. If you change the model or the inference, update the hash, and rename the model file, because the file name is the scorer ID the two clients compare.
- **`game.Game` is not goroutine-safe** — all mutations must come from a single goroutine (game loop in UI)
- **Territory map includes dead stone cells** — `TerritoryMap` treats `deadStones` entries as empty for flood-fill purposes
- **Dead-stone detection can still be wrong** — the network misjudges some seki and positions with unfinished borders (about 3% of Japanese-rules test games). The heuristic fallback is much weaker (seki, nakade). This is acceptable for casual play.
- **`autoFinalize` holds the write lock** — it runs inside `gs.mu.Lock()`, so `DeadStones` and both `AcceptScore` calls happen atomically from the UI perspective (the network pass takes ~0.9 s on 19×19 in WASM, ~0.2 s natively). Do not call any Fyne widget methods from inside it.
- **Hub lock order** — always acquire `challengeMu` before `playerStore.mu` (RLock). Reversing the order causes deadlock.
- **Pair with `pairIfWaiting`** — it checks both players are still waiting under the write lock; a player can receive and accept several challenges.
- **`recv` channel closed by `readPump`** — `signaling.Client.recv` is closed when `readPump` exits. Lobby goroutines use `for msg := range sc.Recv()` and exit cleanly when the connection closes.
- **`newGameScreen` signature** — takes `(app, game, myColor, peer, sig, myID, myName, opponentName)`. For local games pass `nil, "", "", ""` for the last four.
- **`unpairIfPlaying` race** — both players send `game_over`; `unpairIfPlaying` atomically checks and clears `StatusPlaying` under write lock so only one goroutine proceeds to `db.SaveGame`. Never call `unpair` separately before checking — that's the race.
- **Neon Auth session validation** — token validation is done via a SQL query on `neon_auth.session` (Better Auth table). No auth secrets needed — session lookup uses the existing DB connection.
- **The session token is never persisted** — held only in `App.JWT` in memory. If the app restarts, the user must log in again.
- **WASM is not rebuilt automatically** — `go run ./cmd/server` serves whatever `.wasm` is in `./web/`. After any change to `cmd/client` or `internal/ui`, rebuild with `GOOS=js GOARCH=wasm go build -o web/gonzago.wasm ./cmd/client` and hard-refresh the browser (`Ctrl+Shift+R`).

## Deployment (Render)

The server and web client are deployed together at **https://gonzago.onrender.com** via Render's free web service tier.

**render.yaml** defines the service (free tier, native Go runtime). The build command compiles both targets in one step:
1. `GOOS=js GOARCH=wasm go build ./cmd/client` → `web/gonzago.wasm`
2. `cp $(go env GOROOT)/lib/wasm/wasm_exec.js web/`
3. `go build -tags netgo ./cmd/server` → `app` binary

The server starts with `./app` and serves static files from `./web` (default `WEB_DIR`).

Render free tier spins down after inactivity. UptimeRobot (free) pings `/health` every 5 minutes to prevent spin-down.

**Required environment variables (set in Render dashboard):**
- `DATABASE_URL` — Neon connection string (`postgresql://...?sslmode=require`)
- `NEON_AUTH_URL` — from Neon Console → Auth → Auth URL (e.g. `https://ep-xxx.neonauth.aws.neon.tech/neondb/auth`)

Without `NEON_AUTH_URL` the server starts without auth: no `/api/auth/*` endpoints, no session validation, games not saved to DB.

## Client Configuration

**Web client (WASM):** no configuration needed — derives the WebSocket URL from `window.location` automatically (`main_js.go`).

**Desktop client:** connects to `wss://gonzago.onrender.com/ws` by default.

To override for local dev:
1. Edit `.env` in project root: `SERVER_URL=ws://localhost:8080/ws`
2. Or set env var: `$env:SERVER_URL = "ws://localhost:8080/ws"`
3. Or pass as arg: `go run ./cmd/client "ws://localhost:8080/ws"`

**Priority:** CLI arg → `SERVER_URL` env var → `.env` file → hardcoded default

See `.env.example` for the configuration template.
