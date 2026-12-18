#!/bin/sh
# 使い方: sh delay.sh <名前> <ネットワーク> <宛先 host:port> <往復の遅れ> [ホストの口]
# 遅れを足す中継（delay/main.go）を立て直す。ネットワークの中では <名前>:5432 で受ける
name=$1 net=$2 target=$3 rtt=$4 port=$5
docker rm -f "$name" >/dev/null 2>&1
docker run -d --name "$name" --network "$net" ${port:+-p 127.0.0.1:$port:5432} \
  -e LISTEN=:5432 -e TARGET="$target" -e RTT="$rtt" lab-delay >/dev/null
sleep 0.5
