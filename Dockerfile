FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/jellybox-companion ./cmd/jellybox-companion \
 && mkdir -p /out/data /out/music

FROM alpine:3
LABEL org.opencontainers.image.source=https://github.com/JellyBoxPlayer/jellybox-companion
LABEL org.opencontainers.image.licenses=AGPL-3.0-only
RUN apk add --no-cache ffmpeg ca-certificates tzdata
COPY --from=build /out/jellybox-companion /usr/local/bin/jellybox-companion
COPY --from=build --chown=1000:1000 /out/data /data
COPY --from=build /out/music /music
ENV JELLYBOX_CONTAINER=1 LIBRARY=/music DATA_DIR=/data
USER 1000:1000
EXPOSE 4550 7361/udp
VOLUME /data
ENTRYPOINT ["/usr/local/bin/jellybox-companion"]
