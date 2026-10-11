# day004/app-go/Dockerfile と同じマルチステージビルド（コメントの詳細はそちらを参照）
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /api .

FROM scratch
# day12: HTTPSの相手（sentry.io）の証明書を確かめるためのルート証明書。scratchには何も入っていないので、
# ビルド用のイメージ（golang:alpine には ca-certificates が入っている）からコピーする。
# ないと「x509: certificate signed by unknown authority」でSentryに送れない（それまではTLSなしの通信しかなかった）
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /api /api
ENV PORT=8080
# day12: Sentryのリリース名（コミットSHA）。sentry-goは環境変数 SENTRY_RELEASE を読む。
# 実行時ではなくビルド時に焼き込み、イメージの中のコードとリリース名が食い違わないようにする（SHAは秘密ではない）
ARG SENTRY_RELEASE=""
ENV SENTRY_RELEASE=$SENTRY_RELEASE
EXPOSE 8080
USER 65534
ENTRYPOINT ["/api"]
