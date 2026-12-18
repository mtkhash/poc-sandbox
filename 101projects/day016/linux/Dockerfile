# ステップ12: 1台のLinux（Ubuntu）に、apt でLAMPを積み上げる。
# day9・day11 と同じ「systemd を PID 1 で動かす VM っぽい Ubuntu」。EC2/GCE の代わり。
# Compose（web / db を別コンテナ）に対して、「1台に全部入れる」昔ながらの形と比べる。
FROM ubuntu:26.04

# apache2・mariadb-server（MySQL互換。Ubuntuの既定）・php と、ApacheでPHPを動かすための libapache2-mod-php。
# 1つの apt install で、依存（php のモジュール、mariadb のクライアントなど）もまとめて入る
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      systemd systemd-sysv \
      apache2 mariadb-server php libapache2-mod-php php-mysql \
      less sudo ca-certificates \
    && rm -rf /var/lib/apt/lists/*

ENV container=docker
STOPSIGNAL SIGRTMIN+3
CMD ["/sbin/init"]
