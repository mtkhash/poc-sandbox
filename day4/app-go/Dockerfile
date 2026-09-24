# ===== ステージ1: ビルド用（Goコンパイラ入り、数百MB） =====
FROM golang:1.27-alpine AS build

WORKDIR /src

# 依存定義だけ先にコピーしてダウンロード（Node版のpackage.json→npm ciと同じ考え方）
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# CGO_ENABLED=0: Cライブラリに依存しない単体の実行ファイルにする（scratchで動かすため）
# -ldflags="-s -w": デバッグ情報を削ってサイズを小さくする
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /qr-api .

# ===== ステージ2: 実行用（中身が空のイメージに実行ファイルだけ置く） =====
FROM scratch

# ビルドステージから実行ファイルだけを持ってくる。Goコンパイラやソースは最終イメージに入らない
COPY --from=build /qr-api /qr-api

ENV PORT=3000
EXPOSE 3000

# scratchには/etc/passwdが無いのでユーザー名ではなくUID（65534 = nobody）で指定する
USER 65534

ENTRYPOINT ["/qr-api"]
