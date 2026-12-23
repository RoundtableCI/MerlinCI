# One image for merlin-api and merlin-worker. MERLIN_SERVICE picks which one runs
# (set per service on the host), so both always ship from the same build.
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/merlin-api ./cmd/merlin-api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/merlin-worker ./cmd/merlin-worker \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/merlinctl ./cmd/merlinctl

# The debug variant adds a busybox shell, used only to pick the binary below.
FROM gcr.io/distroless/static-debian12:debug-nonroot
WORKDIR /app
COPY --from=build /out/ /app/
COPY configs/ /app/configs/
ENV MERLIN_CONFIG_DIR=/app/configs
ENV MERLIN_SERVICE=merlin-api
ENTRYPOINT ["/busybox/sh", "-c", "exec /app/$MERLIN_SERVICE"]
