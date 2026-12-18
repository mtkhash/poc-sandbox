# ビルドは手元の CPU（$BUILDPLATFORM）で動かし、Go のクロスコンパイルで amd64 を作る（day73 ステップ1）。
# 手元が arm64 の Mac だと、FROM golang を amd64 のまま動かすと QEMU の真似になり、ビルドが 34秒かかった。
FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod ./
COPY *.go ./
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /app .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /app /app
ENTRYPOINT ["/app"]
