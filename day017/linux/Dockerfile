# ステップ13: 1台のLinux（Ubuntu）に、apt でLEMPを積み上げる。
# day16 のステップ12（LAMP: apache2 + libapache2-mod-php）を、LEMP（nginx + php-fpm）に置き換えて差を見る。
# day9・day11・day16 と同じ「systemd を PID 1 で動かす VM っぽい Ubuntu」。EC2/GCE の代わり。
FROM ubuntu:26.04

# nginx・mariadb-server・php-fpm（PHPを別プロセスで動かす）・php-mysql。
# day16 の libapache2-mod-php（ApacheにPHPを組み込む）が、php-fpm（独立したサービス）に変わる
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      systemd systemd-sysv \
      nginx mariadb-server php-fpm php-mysql php-mbstring \
      less sudo ca-certificates curl \
    && rm -rf /var/lib/apt/lists/*

ENV container=docker
STOPSIGNAL SIGRTMIN+3
CMD ["/sbin/init"]
