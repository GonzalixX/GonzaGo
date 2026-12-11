<p align="center">
  <img src="docs/media/banner.svg" alt="GonzaGo" width="100%"/>
</p>

[![Play](https://img.shields.io/badge/play-gonzago.onrender.com-ff4fbf)](https://gonzago.onrender.com/)
![Go 1.24](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)
![WebAssembly](https://img.shields.io/badge/WebAssembly-654FF0?logo=webassembly&logoColor=white)
![WebRTC](https://img.shields.io/badge/WebRTC-333333?logo=webrtc&logoColor=white)

GonzaGo is a two-player Go game (baduk/weiqi) that runs in the browser or as a desktop app. The whole thing is written in Go: the same code compiles to WebAssembly for the web and to a native binary with Fyne for the desktop. During a game the moves go directly between the two players over WebRTC, and the server only takes care of the lobby, logins and stats.

You can play it at [gonzago.onrender.com](https://gonzago.onrender.com/). It's on Render's free tier, so the first visit can take around 30 seconds while the server wakes up.

<p align="center">
  <img src="docs/media/gameplay.gif" alt="A local game on a 13×13 board with a capture in the top-right corner" width="720"/>
</p>

## Features

- 9×9, 13×13 and 19×19 boards, with configurable komi
- Local games (two players on one device) or online games (lobby, challenge and accept)
- Captures, suicide and ko/superko (with Zobrist hashing)
- Japanese scoring
- Dead stones are detected automatically after both players pass by a small KataGo neural network running in the client, so there's no manual marking (more on this below)
- Accounts with Neon Auth, finished games and rankings saved in Neon PostgreSQL

<p align="center">
  <img src="docs/media/login.png" alt="Login screen" width="32%"/>
  <img src="docs/media/menu.png" alt="Main menu" width="32%"/>
  <img src="docs/media/final.png" alt="Board at the end of a game" width="32%"/>
</p>

## How it works

```mermaid
flowchart TB
  subgraph server["Go server (Render)"]
    static["Static files<br/>gonzago.wasm + index.html"]
    sig["WebSocket signaling<br/>lobby · challenges · SDP/ICE relay"]
    api["REST API<br/>/api/auth/* · /api/stats"]
  end
  auth[("Neon Auth")]
  db[("Neon PostgreSQL")]
  web["Web client<br/>Go → WASM"]
  desk["Desktop client<br/>Go + Fyne"]

  web -- "HTTP" --> static
  web <-- "signaling" --> sig
  desk <-- "signaling" --> sig
  web & desk -- "login · stats" --> api
  api --> auth
  api --> db
  web <== "WebRTC DataChannel<br/>moves" ==> desk
```

The server does three things:

1. Serves the WebAssembly build (`gonzago.wasm`, `wasm_exec.js`, `index.html`).
2. Relays the WebRTC offers, answers and ICE candidates so two players can connect to each other. Once the DataChannel is open the server is out of the loop.
3. Handles login through [Neon Auth](https://neon.tech/docs/auth) and saves finished games to PostgreSQL.

Endpoints: `GET /` (the web app), `GET /ws?token=…` (signaling), `GET /health`, `POST /api/auth/register`, `POST /api/auth/login`, `POST /api/auth/forgot-password`, `POST /api/auth/reset-password`, `GET /api/stats`, `GET /api/stats/rankings`.

<details>
<summary>How an online game starts</summary>

```mermaid
sequenceDiagram
  participant A as Player A
  participant S as Server
  participant B as Player B
  A->>S: join lobby (WebSocket)
  B->>S: join lobby (WebSocket)
  A->>S: challenge B
  S->>B: challenge from A
  B->>S: accept
  A->>S: SDP offer + ICE
  S->>B: relay
  B->>S: SDP answer + ICE
  S->>A: relay
  A-->>B: DataChannel open
  Note over A,B: moves go peer-to-peer, each side validates them with the same engine
  A->>S: result (saved to PostgreSQL)
```

</details>

### Why compile Go to WASM instead of writing a JS frontend?

For a normal web product I'd use React or similar, and if the goal were a small WASM binary, Rust would be the better pick. Here the rules engine (ko/superko, captures, scoring, dead stones) is the hard part and it's all in Go. A separate JS frontend would mean writing that logic twice, or sending every move through the server, which defeats the point of a P2P game. With one codebase and two build targets neither problem exists. The cost is a ~40 MB download the first time, behind a loading screen.

### The game engine

- Board logic, captures and suicide are written from scratch with flood-fill (no Go library).
- Ko and superko are checked with Zobrist hashes: the board is snapshotted before each move and restored if the move is illegal.
- Both clients run the same deterministic engine and only send their own moves. Moves from the other player are validated before they're applied.
- Dead stones: when both players pass, each client runs one forward pass of KataGo's smallest network (b6c96, CC0, 2 MB) and the game goes straight to the result. The network is implemented in plain Go, so it runs inside the WASM and desktop binaries, never on the server. It's written to give bit-identical results on every platform, so both players get the same score. The model is downloaded when the first game starts, not on page load. If either player doesn't have it, both fall back to Benson's pass-alive algorithm plus an eye-space heuristic.

  On 2,324 KGS games that ended by counting, the score comes out exact in 87.8% of games (96.8% of Japanese-rules games) and the winner is right in 98.7%, against 64.5% and 87.1% for the old heuristic. Method, numbers and design are in [docs/dead-stones.md](docs/dead-stones.md).
- There's only a public STUN server, no TURN, so players behind some NATs (mobile CGNAT, for example) may not be able to connect. The handshake gives up after 30 seconds.

## Running it locally

To build the desktop client you need Go 1.24+ and a C compiler (GCC or MinGW-w64) with `CGO_ENABLED=1`, because Fyne uses CGO. The server, the WASM build and the tests only need Go.

```powershell
# Build the WASM client
$env:GOOS="js"; $env:GOARCH="wasm"
go build -o web/gonzago.wasm ./cmd/client
$env:GOOS=""; $env:GOARCH=""
Copy-Item "$(go env GOROOT)\lib\wasm\wasm_exec.js" web\

# Start the server (serves /ws and the files in ./web)
go run ./cmd/server
# then open http://localhost:8080
```

On Linux/macOS:

```bash
GOOS=js GOARCH=wasm go build -o web/gonzago.wasm ./cmd/client
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/
go run ./cmd/server
```

Desktop client against the local server:

```powershell
$env:SERVER_URL = "ws://localhost:8080/ws"
$env:CGO_ENABLED = 1
go run ./cmd/client
```

To use accounts and the database locally, copy `.env.example` to `.env` and fill in the Neon credentials. Without them the server runs with no auth: any WebSocket connection is accepted and games aren't saved. The browser login form won't work in that mode, but you can open the console on `http://localhost:8080` and run `launchApp('dev', '', 'Alice')` (another name in a second window to play against yourself).

There's also a terminal version for testing the engine: `go run ./cmd/game-cli`.

To measure dead-stone detection on your own SGF collection (KGS records with territory markup): `go run ./cmd/scorebench <dir>`. To rebuild the model from KataGo's text format: `go run ./cmd/nnconvert <model.txt.gz> web/models/b6c96-ownership.bin`.

## Tests

```bash
go test $(go list ./... | grep -v /cmd/client)   # everything except the desktop entry point
CGO_ENABLED=1 go build ./cmd/client               # desktop build check (needs CGO + OpenGL/X11 headers)
```

GitHub Actions runs gofmt, `go vet`, the tests with `-race`, the dead-stone network tests compiled to WebAssembly under Node (to check both clients compute the same bits) and the server and WASM builds on every push and PR.

## Deployment

The server and the web client run together on [Render](https://render.com) (free tier), configured in `render.yaml`. The build compiles the WASM client into `web/`, copies `wasm_exec.js` and builds the server, which then serves everything. It needs two environment variables:

| Variable | Value |
|---|---|
| `DATABASE_URL` | Neon connection string (`postgresql://...?sslmode=require`) |
| `NEON_AUTH_URL` | Neon Console → Auth → Auth URL |

The free tier sleeps when idle, so [UptimeRobot](https://uptimerobot.com) pings `/health` every 5 minutes.

## Project layout

```
cmd/
  client/       desktop (main.go) and WASM (main_js.go) entry points
  server/       server entry point
  game-cli/     terminal game for testing the engine
  scorebench/   dead-stone benchmark on finished SGF games
  nnconvert/    converts a KataGo model to the compact client format
internal/
  gamestate/    board, ko detection, game state machine
  scoring/      territory, Japanese scoring, dead stones
  katago/       KataGo ownership network in pure Go (deterministic inference)
  p2p/          WebRTC DataChannel protocol
  signaling/    WebSocket client (nhooyr.io/websocket, works in WASM)
  server/       lobby, challenges, SDP relay
  auth/         Neon Auth client
  db/           PostgreSQL (users, games, stats)
  wire/         message types shared by client and server
  ui/           Fyne screens
web/index.html  WASM loader page
web/models/     dead-stone network (served as a static file)
render.yaml     Render config
```
