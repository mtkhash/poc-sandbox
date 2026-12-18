#!/usr/bin/env bash
# day62: cap.sh <名前> <コンテナ> <ポート> <コマンド…>。コンテナの名前空間の lo と eth0 で捕まえ、cap/<名前>.pcap に書く
cd "$(dirname "$0")"
name=$1 ctr=$2 port=$3; shift 3
docker rm -f day62-cap >/dev/null 2>&1
docker run -d --name day62-cap --network container:$ctr --cap-add NET_RAW --cap-add NET_ADMIN -v "$PWD/cap:/cap" day62-tshark \
  tcpdump -i any -U -s 0 -w /cap/$name.pcap "tcp port $port" >/dev/null
sleep 1.5
"$@"
sleep 1
docker stop -t 2 day62-cap >/dev/null; docker rm day62-cap >/dev/null
