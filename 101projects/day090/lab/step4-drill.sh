#!/usr/bin/env bash
# day90 ステップ4: 複製を丸ごと捨て（DB と画像のボリューム）、空の環境から戻し、外から使えるまでの秒を工程ごとに数える
#   bash step4-drill.sh sns-only | logical | logical-j4 | physical
set -eu
cd "$(dirname "$0")"
M=$1; export ARCHIVE_TIMEOUT=60
now() { python3 -c 'import time;print(time.time())'; }
lap() { local n; n=$(now); python3 -c "print(f'  $1\t{$n-$L:.1f} 秒')"; L=$n; }
bash dc.sh --profile '*' down >/dev/null 2>&1
docker volume rm sns90_db-data sns90_storage-data sns90_archive >/dev/null
docker run --rm -v sns90_archive:/a postgres:18-alpine chown postgres:postgres /a
echo "== $M"; S=$(now); L=$S
if [ "$M" = physical ]; then
  bash dc.sh create db >/dev/null 2>&1
  docker run --rm -v sns90_backup:/b:ro -v sns90_db-data:/d postgres:18-alpine sh -c '
    mkdir -p /d/18 && cp -a /b/physical /d/18/docker && cd /d/18/docker && touch recovery.signal && echo "restore_command = '"'cp /backup/wal/%f %p'"'" >> postgresql.auto.conf && chown -R postgres:postgres /d'
  lap "ファイルを写す"
  bash dc.sh up -d --wait db >/dev/null 2>&1
  until [ "$(docker exec sns90-db-1 psql -U app -d sns -Atc 'select pg_is_in_recovery()')" = f ]; do sleep 0.2; done
  lap "WAL を当てて昇格"
else
  bash dc.sh up -d --wait db >/dev/null 2>&1
  lap "空の db（マイグレーション）"
  J=1; [ "$M" = logical-j4 ] && J=4
  DBS="sns bff ledger keys"; [ "$M" = sns-only ] && DBS=sns
  for d in $DBS; do docker exec sns90-db-1 pg_restore -U app --clean --if-exists -j $J -d $d /backup/logical/$d.dump; lap "pg_restore $d"; done
fi
if [ "$M" != sns-only ]; then
  bash dc.sh create storage >/dev/null 2>&1
  docker run --rm -v sns90_backup:/b:ro -v sns90_storage-data:/s alpine tar xf /b/storage.tar -C /s; lap "画像"
fi
bash dc.sh up -d db api >/dev/null 2>&1
WAIT=120; [ "$M" = sns-only ] && WAIT=10
R=$(python3 check.py $WAIT || true); lap "api を起こして使えるまで"
python3 -c "print(f'  合計\t{$(now)-$S:.1f} 秒')"
echo "  $R"
docker exec sns90-db-1 psql -U app -d sns -Atc "select '  投稿の数 '||count(*)||' / DB '||pg_size_pretty(pg_database_size('sns')) from posts"
