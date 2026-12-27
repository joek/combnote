# The web app is the same for all processors, so it is built on the native one.
FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web ./
RUN npm run build && node licenses.mjs > /licenses.txt

# Go builds for other processors by itself, which is much faster than emulating them.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/combnote ./cmd/combnote && mkdir /out/data
COPY --from=web /licenses.txt /tmp/web-licenses.txt
RUN scripts/licenses.sh > /out/THIRD_PARTY_LICENSES && cat /tmp/web-licenses.txt >> /out/THIRD_PARTY_LICENSES

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/combnote /combnote
COPY --from=build --chown=nonroot:nonroot /out/data /data
COPY LICENSE NOTICE /
COPY --from=build /out/THIRD_PARTY_LICENSES /
ENV COMBNOTE_DATA_DIR=/data
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/combnote", "healthcheck"]
ENTRYPOINT ["/combnote"]
