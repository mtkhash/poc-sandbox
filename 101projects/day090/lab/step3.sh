#!/usr/bin/env bash
# day90 ステップ3: 毎秒1件の投稿を入れ続け、db を強制終了し、db のボリュームを使わずに（＝失ったものとして）戻して、消えた投稿を数える
#   bash step3.sh 名前 archive_timeout の秒 投稿を続ける秒
set -eu
cd "$(dirname "$0")"
N=$1 T=$2 SECS=$3 O=out3/$1
rm -f "$O".*
sql() { docker exec sns90-db-1 psql -U app -d sns -Atc "$1"; }
export ARCHIVE_TIMEOUT=$T
docker rm -f sns90-recv-1 >/dev/null 2>&1 || true
bash dc.sh up -d --wait db api >/dev/null 2>&1
bash dc.sh up -d recv >/dev/null 2>&1
# 丸ごとのコピー2種: 論理（pg_dump）と物理（pg_basebackup）
docker volume rm -f sns90_base >/dev/null; docker run --rm -v sns90_base:/base postgres:18-alpine chown postgres:postgres /base
docker exec sns90-db-1 pg_dump -U app -Fc sns > "$O.dump"
docker run --rm -u postgres --network sns90_default -e PGPASSWORD=sns_repl -v sns90_base:/base postgres:18-alpine pg_basebackup -h db -U sns_repl -D /base/data -X none -c fast
A0=$(docker exec sns90-db-1 sh -c 'ls /archive | wc -l'); L0=$(sql "select pg_current_wal_lsn()"); C0=$(date +%s)
python3 post.py 1 "$SECS" "$O.acked" > "$O.post" &
P=$!
while kill -0 $P 2>/dev/null; do
  sleep 30
  echo "$(( $(date +%s) - C0 )) $(sql "select pg_wal_lsn_diff(pg_current_wal_lsn(), '$L0')") $(docker exec sns90-db-1 sh -c 'ls /archive | wc -l')" >> "$O.wal"
done
wait $P || true
docker kill sns90-db-1 >/dev/null; KILL=$(date +%s)
echo "== $N: archive_timeout=${T}s $(tail -1 "$O.post")  WAL（秒 バイト 保管した数、始め ${A0}）: $(tail -1 "$O.wal")"
cut -f3 "$O.acked" | sort > "$O.ids"
# 戻す: 丸ごとのコピーに、保管した WAL だけを当てる
restore() { # 名前 restore_command
  docker rm -f sns90-restore >/dev/null 2>&1 || true
  docker run -d --name sns90-restore -v sns90_base:/base:ro -v sns90_archive:/archive:ro -v sns90_recv:/recv:ro --entrypoint sh postgres:18-alpine -c "
    mkdir -p /r && cp -a /base/data /r/ && chown -R postgres:postgres /r && touch /r/data/recovery.signal && chown postgres /r/data/recovery.signal
    exec su postgres -c \"postgres -D /r/data -c archive_mode=off -c recovery_target_timeline=current -c restore_command='$2'\"" >/dev/null
  for _ in $(seq 120); do [ "$(docker exec sns90-restore psql -U app -d sns -Atc 'select pg_is_in_recovery()' 2>/dev/null)" = f ] && break; sleep 0.5; done
  docker exec sns90-restore psql -U app -d sns -Atc "select id from posts" | sort > "$O.got"
  report "$1"; docker rm -f sns90-restore >/dev/null
}
report() { python3 - "$1" "$O" <<'PY'
import sys
n, o = sys.argv[1:]
got = set(open(o + ".got").read().split()); a = [l.split("\t") for l in open(o + ".acked")]
lost = [float(t) for t, _, i in a if i.strip() not in got]
last = max(float(t) for t, _, _ in a)
print(f"{n}\t戻った {len(a)-len(lost)}/{len(a)} 件\t消えた {len(lost)} 件\t消えた幅 {last-min(lost)+1:.0f} 秒" if lost else f"{n}\t戻った {len(a)}/{len(a)} 件\t消えた 0 件")
PY
}
# dump だけ
docker run -d --name sns90-dump -e POSTGRES_USER=app -e POSTGRES_PASSWORD=app -e POSTGRES_DB=sns postgres:18-alpine >/dev/null
until docker exec sns90-dump pg_isready -h 127.0.0.1 -U app -d sns >/dev/null 2>&1; do sleep 0.5; done
docker exec -i sns90-dump pg_restore -U app -d sns --no-owner --no-privileges < "$O.dump"
docker exec sns90-dump psql -U app -d sns -Atc "select id from posts" | sort > "$O.got"; report "pg_dump だけ"; docker rm -f sns90-dump >/dev/null
restore "WAL の保管" "cp /archive/%f %p"
restore "pg_receivewal" "cp /recv/%f %p || cp /recv/%f.partial %p"
rm -f "$O.got" "$O.ids" "$O.dump"
