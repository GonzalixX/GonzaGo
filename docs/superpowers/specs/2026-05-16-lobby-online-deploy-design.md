# GonzaGo — Lobby Online & Despliegue fly.io

**Fecha:** 2026-05-16  
**Estado:** Aprobado

## Contexto

El servidor actual usa un sistema de **códigos de sala** de 4 palabras para emparejar jugadores. Los dos jugadores se tienen que coordinar fuera de la app (compartir el código) y no hay visibilidad de quién está disponible para jugar. El objetivo es sustituir ese sistema por un **lobby en tiempo real**: lista de jugadores conectados, sistema de retos y despliegue en fly.io para que la app funcione online de verdad.

## Alcance

- Reemplazar completamente el sistema de sala-por-código con un lobby de jugadores
- Nuevo protocolo de mensajes WebSocket (servidor ↔ cliente)
- Nueva pantalla de lobby en la UI (fyne)
- Volver al lobby al terminar una partida online
- Despliegue del servidor en fly.io (imagen `FROM scratch`, mínimo footprint)

## Protocolo de mensajes (nuevo)

El `SignalMessage` actual añade campos y los tipos cambian.

### Cliente → Servidor

| `Type`               | Campos relevantes             | Cuándo                                      |
|----------------------|-------------------------------|---------------------------------------------|
| `register`           | `Name string`                 | Primera acción tras conectar                |
| `challenge`          | `TargetID string`             | Retar a un jugador (solo si está `waiting`) |
| `challenge_response` | `ChallengerID`, `Accept bool` | Aceptar o rechazar reto                     |
| `game_over`          | —                             | Al terminar la partida → vuelve al lobby    |
| `offer`              | `Payload json.RawMessage`     | SDP offer (igual que antes)                 |
| `answer`             | `Payload json.RawMessage`     | SDP answer (igual que antes)                |
| `ice_candidate`      | `Payload json.RawMessage`     | ICE candidate (igual que antes)             |

### Servidor → Cliente

| `Type`               | Campos relevantes                        | Descripción                                 |
|----------------------|------------------------------------------|---------------------------------------------|
| `welcome`            | `PlayerID string`, `Players []PlayerInfo`| Tras `register`, confirma ID y lista actual |
| `lobby_update`       | `Players []PlayerInfo`                   | Broadcast cuando cambia el lobby            |
| `challenge_received` | `ChallengerID`, `ChallengerName string`  | Avisa al retado                             |
| `challenge_accepted` | `TargetName string`                      | Avisa al retador: aceptado                  |
| `challenge_rejected` | `TargetName string`                      | Avisa al retador: rechazado                 |
| `game_start`         | `Role string` (`black`/`white`)          | Ambos → empezar WebRTC                      |
| `opponent_left`      | —                                        | El rival se desconectó durante la partida   |
| `error`              | `ErrorText string`                       | Errores genéricos                           |

```go
type PlayerInfo struct {
    ID     string
    Name   string
    Status string // "waiting" | "playing"
}

type SignalMessage struct {
    Type         string
    PlayerID     string
    Name         string
    TargetID     string
    ChallengerID string
    Accept       bool
    Role         string
    Players      []PlayerInfo
    Payload      json.RawMessage
    ErrorText    string
}
```

El enrutamiento de `offer`/`answer`/`ice_candidate` se hace por `PartnerID` del `Player`, sin código de sala.

## Servidor (`internal/server/`)

### Archivos afectados

| Archivo           | Cambio                                                       |
|-------------------|--------------------------------------------------------------|
| `room.go`         | **Eliminar** — reemplazado por `player.go`                   |
| `player.go`       | **Nuevo** — `Player`, `PlayerStore`                          |
| `hub.go`          | **Reescribir** — nueva lógica de lobby, nuevos handlers      |
| `hub_test.go`     | Actualizar tests                                             |
| `room_test.go`    | **Eliminar**                                                 |

### `player.go`

```go
type PlayerStatus = string
const (
    StatusWaiting PlayerStatus = "waiting"
    StatusPlaying PlayerStatus = "playing"
)

type Player struct {
    ID        string
    Name      string
    Status    PlayerStatus
    Client    *Client
    PartnerID string
}

type PlayerStore struct {
    mu      sync.RWMutex
    players map[string]*Player
}
```

### `hub.go` — handlers nuevos

- `handleRegister` → UUID al cliente, añade al PlayerStore como `waiting`, envía `welcome`, broadcast `lobby_update`
- `handleChallenge` → valida que el target existe y está `waiting`, envía `challenge_received` al target; si no es válido, envía `error` al retador
- `handleChallengeResponse` → si `Accept=true`: marca ambos como `playing`, setea `PartnerID` mutuamente, envía `game_start` (role `black` al retador, `white` al retado), broadcast `lobby_update`; si `Accept=false`: envía `challenge_rejected` al retador
- `handleGameOver` → marca ambos como `waiting`, limpia `PartnerID`, broadcast `lobby_update`. Idempotente: si el jugador ya está `waiting` (p.ej. llegaron dos `game_over` del mismo par), es un no-op.
- `handleOffer/Answer/ICE` → enrutan al `PartnerID` del emisor (no a una sala)
- `handleDisconnect` → si estaba `playing`: envía `opponent_left` al partner y lo marca como `waiting`; elimina jugador del store; broadcast `lobby_update`

**Gestión de retos pendientes:** `map[challengerID]targetID` con mutex en Hub. Si el retado se desconecta antes de responder, el reto se cancela silenciosamente (el retador no recibe nada — simplemente no aparece más en la lista).

**Reto ya tiene un reto pendiente:** si el jugador A ya tiene un reto pendiente y llega otro de B, se rechaza con `error` ("jugador ocupado").

## Signaling client (`internal/signaling/client.go`)

`Message` se actualiza para reflejar el nuevo `SignalMessage`:
- Añadir `PlayerID`, `Name`, `TargetID`, `ChallengerID`, `Accept bool`, `Role`, `Players []PlayerInfo`
- Eliminar `RoomCode`

No hay cambios en la lógica de pumps o canales.

## UI (`internal/ui/`)

### Flujo nuevo

```
Menú principal
    ↓ [Online]
Diálogo: "Tu nombre" → OK
    ↓
Connect + register
    ↓ welcome
Pantalla Lobby
    ↓ [Retar] en un jugador
    ↓
Diálogo en el retado: "X te reta. ¿Aceptar?"
    ↓ Acepta
game_start → doWebRTCHandshake (mismo código que antes)
    ↓
Pantalla de Juego
    ↓ Partida termina (PhaseEnded detectado localmente)
Cada cliente envía game_over al servidor
    ↓ servidor marca ambos como waiting (idempotente)
ambos reciben lobby_update → Pantalla Lobby
```

### Pantalla Lobby (`ShowLobby`)

```
┌─────────────────────────────────────────┐
│  GonzaGo — Lobby                        │
│  Tú: Gonza  [esperando]                 │
├─────────────────────────────────────────┤
│  Jugadores conectados:                  │
│                                         │
│  ● Carlos      [esperando]  [Retar]     │
│  ○ Ana         [jugando]                │
│  ○ Luis        [jugando]                │
├─────────────────────────────────────────┤
│              [Volver al menú]           │
└─────────────────────────────────────────┘
```

- Lista se actualiza al recibir `lobby_update` (desde goroutine → `fyne.Do()`)
- Botón "Retar" solo aparece para jugadores en estado `waiting` que no sean tú mismo
- Al recibir `challenge_received` → diálogo emergente (no bloquea la UI)
- Al recibir `game_start` → `doWebRTCHandshake` igual que antes

### Archivos UI afectados

| Archivo     | Cambio                                                                          |
|-------------|---------------------------------------------------------------------------------|
| `lobby.go`  | Reescribir: eliminar `ShowCreateOnline`/`ShowJoinOnline`, añadir `ShowLobby`   |
| `game.go`   | Al terminar partida online: llamar `ShowLobby` en lugar del menú principal     |
| `app.go`    | Sin cambios                                                                     |

`doWebRTCHandshake` se puede reutilizar prácticamente igual — recibe el `role` del `game_start` como parámetro directo (antes lo leía del mensaje `joined`). Cambio mínimo.

## Despliegue fly.io

### `Dockerfile`

```dockerfile
FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o server ./cmd/server

FROM alpine:3.20
RUN adduser -D app
USER app
COPY --from=builder /app/server /usr/local/bin/server
EXPOSE 8080
ENTRYPOINT ["server"]
```

`FROM alpine` en lugar de `FROM scratch`: añade ~5MB a la imagen pero incluye certificados TLS y shell de debug. Permite hacer `fly ssh console` si algo falla en producción. El consumo de RAM en tiempo de ejecución es idéntico.

El flag `-ldflags="-s -w"` elimina símbolos de debug → binario ~30% más pequeño.

### `fly.toml`

```toml
app = "gonzago-server"
primary_region = "mad"

[build]

[env]
  GOMEMLIMIT = "200MiB"

[http_service]
  internal_port = 8080
  force_https = true
  auto_stop_machines = true
  auto_start_machines = true

  [[http_service.checks]]
    path = "/health"
    interval = "30s"
    timeout = "5s"

[[vm]]
  memory = "256mb"
  cpu_kind = "shared"
  cpus = 1
```

`GOMEMLIMIT = "200MiB"` → el GC de Go libera memoria agresivamente antes de acercarse al límite de fly.io (256MB). En la práctica el servidor usará ~15-25MB, pero es buena práctica.  
`auto_stop_machines = true` → la VM se para sola cuando no hay tráfico (free tier).  
`auto_start_machines = true` → arranca al primer request (cold start ~1-2s, aceptable para WebSocket).

### URL de producción

fly.io asigna `wss://gonzago-server.fly.dev/ws` con TLS automático.  
El cliente ya soporta `SERVER_URL` como variable de entorno — se pasa al compilar o al lanzar:

```powershell
$env:SERVER_URL = "wss://gonzago-server.fly.dev/ws"
go run ./cmd/client
```

Para builds de distribución, se puede hacer que `SERVER_URL` tenga como default la URL de producción.

## Verificación

1. **Tests servidor:**
   ```powershell
   go test ./internal/server/... -v
   ```
   Deben pasar todos los casos: register, challenge, accept/reject, game_over, disconnect.

2. **Test end-to-end local:**
   ```powershell
   go run ./cmd/server          # Terminal 1
   go run ./cmd/client          # Terminal 2 (jugador A)
   go run ./cmd/client          # Terminal 3 (jugador B)
   ```
   Verificar: lobby visible en ambos, reto funciona, partida se inicia, al terminar vuelven al lobby.

3. **Build del servidor:**
   ```powershell
   CGO_ENABLED=0 go build -o server.exe ./cmd/server
   ```
   Debe compilar sin errores.

4. **Despliegue fly.io:**
   ```bash
   fly deploy
   fly logs          # verificar que arranca sin errores
   fly status        # health check verde
   ```

5. **Test online:**
   Lanzar dos clientes apuntando a `wss://gonzago-server.fly.dev/ws` y verificar el flujo completo.
