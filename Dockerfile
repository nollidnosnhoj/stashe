FROM --platform=$BUILDPLATFORM node:24-bookworm-slim AS assets
WORKDIR /src
COPY package*.json ./
RUN npm ci
COPY build-editor.mjs styles.css *.templ ./
RUN mkdir static && npm run build

FROM --platform=$BUILDPLATFORM sqlc/sqlc:1.31.1 AS queries
WORKDIR /src
COPY sqlc.yaml ./
COPY db/ db/
RUN ["/workspace/sqlc", "generate"]

FROM --platform=$BUILDPLATFORM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go install github.com/a-h/templ/cmd/templ@v0.3.1118
COPY --from=queries /src/internal/store internal/store
COPY db/migrations/ db/migrations/
COPY *.go *.templ ./
COPY --from=assets /src/static static
COPY static/app.js static/
RUN templ generate
ARG TARGETARCH
RUN CGO_ENABLED=0 GOARCH=$TARGETARCH go build -trimpath -o /stashe . && mkdir /data

FROM scratch
COPY --from=build --chown=10001:10001 /data /data
COPY --from=build /stashe /stashe
USER 10001:10001
ENV ADDR=:8080 DB_PATH=/data/stashe.db
EXPOSE 8080
ENTRYPOINT ["/stashe"]
