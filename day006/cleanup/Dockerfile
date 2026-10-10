# day011 ステップ4: api cleanup をComposeの中で定期実行するためのイメージ。
# apiのイメージは scratch でシェルもcronもないので、Alpine（BusyBoxのcrond・sh・sleepが入っている）に同じバイナリを入れる。
# day006/api は compose.cleanup.yaml の additional_contexts で api という名前で渡す
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY --from=api go.mod go.sum ./
RUN go mod download
COPY --from=api . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /api .

FROM alpine:3.24
COPY --from=build /api /usr/local/bin/api
COPY crontab /etc/crontabs/root
# -f: フォアグラウンドで動かす（PID 1の子として居続ける）。
# -d 8: crond自身のログを標準エラーに出す（既定はsyslogで、コンテナにはsyslogがないので消える）。8は一番静かなレベル
# ジョブの出力は、Debianのcronと違ってメールにされず、crondのstdout・stderrにそのまま出る（docker logs で見える）。
# 環境変数もcrondのもの（Composeの environment）がそのままジョブに渡る
CMD ["crond", "-f", "-d", "8"]
