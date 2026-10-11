# day009/linux と同じ「systemdをPID 1で動かすUbuntu」に、cronと day6 の api バイナリ（api cleanup 用）を足す。
# day006/api は名前付きのビルドコンテキストで渡す（day011/README.md のビルド手順を参照）:
#   docker build -t day11-linux --build-context api=../../day006/api .

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY --from=api go.mod go.sum ./
RUN go mod download
COPY --from=api . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /api .

FROM ubuntu:26.04
# cron: 今回の主役。rsyslog: cronの実行記録（CRON[...]: (user) CMD (...)）を /var/log/syslog にも書き出す
# postgresql-client: DBの状態をコンテナの中から確かめる用
# tzdata: タイムゾーンのデータ（/usr/share/zoneinfo）。Dockerのubuntuイメージには入っていないので、
#         入れないと systemd-analyze calendar で "America/New_York" などを解釈できない（ステップ6-3）
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      systemd systemd-sysv cron rsyslog postgresql-client tzdata less sudo \
    && rm -rf /var/lib/apt/lists/*

# /usr/local/bin は対話シェルのPATHには入っているが、cronの既定のPATH（/usr/bin:/bin）には入っていない
COPY --from=build /api /usr/local/bin/api

# cronのジョブを動かす一般ユーザー
RUN useradd -m -s /bin/bash app

ENV container=docker
STOPSIGNAL SIGRTMIN+3
CMD ["/sbin/init"]
