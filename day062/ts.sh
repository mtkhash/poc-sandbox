#!/usr/bin/env bash
# day62: ts.sh <名前> [tshark の引数…]。cap/<名前>.pcap を、5432 は pgsql・3306 は mysql として読む
cd "$(dirname "$0")"
name=$1; shift
docker run --rm -v "$PWD/cap:/cap" day62-tshark tshark -r /cap/$name.pcap -d tcp.port==5432,pgsql -d tcp.port==3306,mysql "$@" 2>/dev/null
