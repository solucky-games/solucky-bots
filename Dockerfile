# Build context is this repository's root.

# The site: a static Nuxt build that the Go binary embeds.
FROM oven/bun:1.4.5-alpine AS site
WORKDIR /src/web
COPY web/package.json web/bun.lock ./
# Without the scripts: postinstall's `nuxt prepare` needs the source, and `nuxt generate` prepares anyway.
RUN bun install --frozen-lockfile --ignore-scripts
COPY web ./
RUN bun run build

FROM golang:1.27-alpine AS build
WORKDIR /src
# Dependencies resolve in their own layer so a source-only change does not re-download them.
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
COPY --from=site /src/web/dist ./web/dist
# The test suite is a build gate: an image that cannot pass its own tests should never reach a
# registry.
RUN go vet ./... && go test ./internal/...
# -trimpath strips local paths from panics; -s -w drops the symbol table and DWARF.
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/solucky-bots ./cmd/solucky-bots

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/solucky-bots /solucky-bots
ENV DATA_DIR=/data
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/solucky-bots"]
