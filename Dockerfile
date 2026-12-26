# The web app is the same for all processors, so it is built on the native one.
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web ./
RUN npm run build

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/beekeeper ./cmd/beekeeper && mkdir /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/beekeeper /beekeeper
COPY --from=build --chown=nonroot:nonroot /out/data /data
COPY LICENSE NOTICE /
ENV BEEKEEPER_DATA_DIR=/data
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/beekeeper", "healthcheck"]
ENTRYPOINT ["/beekeeper"]
