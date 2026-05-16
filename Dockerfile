FROM golang:1.24-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .

# Build del servidor de señalización
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o server ./cmd/server

# Build del cliente WASM (no necesita CGO)
RUN GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o web/gonzago.wasm ./cmd/client

# Runtime de Go para WASM (Go 1.21+ usa lib/wasm/, versiones anteriores misc/wasm/)
RUN cp $(go env GOROOT)/lib/wasm/wasm_exec.js web/ || \
    cp $(go env GOROOT)/misc/wasm/wasm_exec.js web/

FROM alpine:3.20
RUN adduser -D app
USER app
COPY --from=builder /app/server /usr/local/bin/server
COPY --from=builder /app/web/gonzago.wasm /var/www/gonzago/gonzago.wasm
COPY --from=builder /app/web/wasm_exec.js /var/www/gonzago/wasm_exec.js
COPY web/index.html /var/www/gonzago/index.html
EXPOSE 8080
ENTRYPOINT ["server"]
