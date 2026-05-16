# GonzaGo

Juego de Go para 2 jugadores con conectividad P2P (WebRTC) y servidor de señalización WebSocket. Interfaz nativa de escritorio con Fyne.

## Requisitos

- Go 1.22+
- GCC/MinGW-w64 con `CGO_ENABLED=1` (necesario para compilar el cliente Fyne)

## Levantar para jugar (usuario final)

El servidor de señalización debe estar operativo. Cada jugador ejecuta el cliente:

```powershell
go run ./cmd/client
```

Uno de los dos crea la sala y comparte el código de 4 palabras. El otro lo introduce para unirse.

## Levantar para desarrollo (local, múltiples instancias)

**1. Servidor de señalización en localhost:**

```powershell
go run ./cmd/server
```

Por defecto escucha en `:8080`.

**2. Cliente(s) apuntando a localhost:**

Abre tantas terminales como jugadores quieras simular:

```powershell
go run ./cmd/client
```

> El cliente usa la URL del servidor configurada en la UI o en las variables de entorno. Apunta a `ws://localhost:8080` para desarrollo local.

**3. Juego CLI (sin GUI, para pruebas rápidas de motor):**

```powershell
go run ./cmd/game-cli
```

## Tests

```powershell
go test ./internal/...
```
