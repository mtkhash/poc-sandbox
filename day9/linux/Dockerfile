# systemdをPID 1で動かす「VMっぽい」Ubuntu。/var/log や journalctl を手元で触るための学習用
# （本来コンテナは1プロセスが基本。ここではEC2/GCEの代わりとして使う）
FROM ubuntu:26.04

# rsyslog: journaldが受け取ったログを /var/log/syslog・auth.log などのテキストファイルに書き出す
# openssh-server: ログイン失敗を auth.log に出させる題材
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      systemd systemd-sysv rsyslog logrotate nginx openssh-server curl less sudo \
    && rm -rf /var/lib/apt/lists/*

# systemdに「コンテナの中で動いている」と伝え、停止シグナルもsystemd流（SIGRTMIN+3）にする
ENV container=docker
STOPSIGNAL SIGRTMIN+3

CMD ["/sbin/init"]
