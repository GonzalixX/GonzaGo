# GonzaGo UI Redesign — Design Spec

## Summary

Redesign all UI screens to a **Deep Violet + Neon Magenta** aesthetic. Priority: game screen. Secondary: all other screens (login, register, menu, lobby, forgot-password, reset-password) get the same palette applied consistently but without detailed per-screen design.

## Color Palette

| Token | Value | Use |
|---|---|---|
| `colWindowBg` | `#1a1020` | Window/screen background |
| `colBoardBg` | `#2e1f42` | Board background (lighter than window so black stones are visible) |
| `colGrid` | `rgba(255,60,180, 0.32)` | Grid lines |
| `colHoshi` | `rgba(255,60,180, 0.55)` | Star point dots |
| `colNeon` | `#ff3cb4` | Primary neon accent (magenta) |
| `colNeonDim` | `rgba(255,60,180, 0.22)` | Borders, separators |
| `colTextPrimary` | `#f0e8ff` | Main text |
| `colTextDim` | `rgba(255,60,180, 0.45)` | Secondary labels |
| `colBlackStone` | gradient `#3a2a50 → #080610` | Black stones |
| `colWhiteStone` | gradient `#ffffff → #c0b8d8` | White stones |

## Approach

**Custom Fyne Theme** (`internal/ui/theme.go`) implementing `fyne.Theme` with the violet/magenta colors. Standard widgets (inputs, labels, separators, dialogs) inherit it automatically.

Custom rendering only where needed:
- Board colors (already custom `canvas.Raster` in `board.go`)
- Floating HUD containers (using `container.NewStack` + `container.NewBorder`)
- Score card overlay (custom positioned container)

## Game Screen (Priority)

### Layout
Replace current `container.NewBorder` (board + sidebar) with `container.NewStack`:
- Layer 0: board widget fills entire area
- Layer 1: floating HUDs (absolute positioned via `container.NewWithoutLayout`)

### Floating HUDs

**Top-left — Opponent pill:**
- Stone dot (white or black) + name + captures
- Komi shown only if opponent is White (komi benefits White)
- Dimmed when not opponent's turn: `colNeonDim` border, dimmed text

**Top-right — My pill:**
- Stone dot + name + captures
- Komi shown only if I am White
- **Active when my turn**: bright `colNeon` border + `box-shadow` glow equivalent (`canvas.Rectangle` with neon color behind pill)

**Turn indication:** the active player's pill gets a bright neon border and the name turns `colNeon` with emphasis. The inactive pill is muted.

**Bottom-center pill:**
- During `PhasePlaying`: PASS button + RESIGN button
- During `PhaseScoring`: ACCEPT button + REJECT button (PASS/RESIGN hidden)
- During `PhaseEnded`: empty / hidden

### Board Visual Updates (`board.go`)
- `colBg` → `#2e1f42` (was `#dcb45a`)
- `colGrid` → `rgba(255,60,180, 0.32)` (was brown)
- `colBlackStone` → radial gradient dark purple-black
- `colWhiteStone` → radial gradient white-to-lavender
- `colLastBlack` / `colLastWhite` → magenta neon dot with glow (feGaussianBlur equivalent: draw multiple circles at decreasing opacity)
- Hoshi dots → `rgba(255,60,180, 0.55)`
- Territory overlay: `colTerBlack` → `rgba(10,5,20, 0.65)`, `colTerWhite` → `rgba(240,232,255, 0.45)`
- Dead stone X → `colNeon` (#ff3cb4)

### Score Card Overlay (PhaseScoring / PhaseEnded)

Floating card centered on top of the board (via `container.NewStack`):
```
┌─────────────────────────────┐
│  RESULTADO FINAL            │
│  ○ Black   terr 8 + cap 1 = 9.0   │
│  ● White   terr 6 + cap 2 + komi 6.5 = 14.5  [WIN] │
│  ─────────────────────────  │
│       [✓ ACCEPT]  [✗ REJECT]      │
└─────────────────────────────┘
```
Only visible during `PhaseScoring` and `PhaseEnded`. In `PhaseEnded`, hide ACCEPT/REJECT.

## Other Screens (login, register, menu, lobby, forgot-password, reset-password)

Apply the Fyne theme — all standard widgets adopt the violet/magenta colors. No layout changes needed. The theme alone transforms these screens.

Minor per-screen tweaks:
- Buttons: `widget.HighImportance` buttons use `colNeon` (via theme's `ButtonColor`)
- Danger buttons (Resign, Logout): `widget.DangerImportance` → dimmed magenta/red
- Backgrounds: theme `BackgroundColor` → `#1a1020`
- Input borders, placeholders, separators → `colNeonDim`

## Browser Testing in Plan

Each implementation step ends with: rebuild WASM (`GOOS=js GOARCH=wasm go build`), run server (`go run ./cmd/server`), open browser and verify. Desktop client tested separately with `go run ./cmd/client`.

## Files Changed

| File | Change |
|---|---|
| `internal/ui/theme.go` | New — custom Fyne theme |
| `internal/ui/board.go` | Color constants + glow last-move |
| `internal/ui/game.go` | Game screen layout (Stack + floating HUDs + score card) |
| `cmd/client/main_js.go` | Wire up theme on app start |
| `cmd/client/main.go` | Wire up theme on app start |
| `internal/ui/login.go` | No layout change (theme auto-applies) |
| `internal/ui/register.go` | No layout change |
| `internal/ui/lobby.go` | No layout change |
