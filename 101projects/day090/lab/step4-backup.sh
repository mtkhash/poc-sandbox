#!/usr/bin/env bash
# day90 ステップ4: 複製のバックアップを2通り取る（ボリューム sns90_backup へ）。logical = pg_dump ×4＋ロール、physical = base backup。画像はボリュームの写し
set -eu
cd "$(dirname "$0")"
T() { python3 -c 'import time;print(time.time())'; }
el() { python3 -c "print(f'{$2-$1:.1f}')"; }
docker run --rm -v sns90_backup:/b postgres:18-alpine sh -c 'rm -rf /b/* && chown postgres:postgres /b'
PG="docker run --rm -u postgres --network sns90_default -e PGPASSWORD=app -v sns90_backup:/b postgres:18-alpine"
a=$(T); $PG sh -c 'mkdir /b/logical && for d in sns bff ledger keys; do pg_dump -h db -U app -Fc -f /b/logical/$d.dump $d || exit 1; done; pg_dumpall -h db -U app --roles-only -f /b/logical/roles.sql'; b=$(T); echo "logical	$(el $a $b) 秒"
docker exec sns90-db-1 sh -c 'rm -f /archive/*'   # 古い WAL は新しい base backup の後は要らない
a=$(T); docker run --rm -u postgres --network sns90_default -e PGPASSWORD=sns_repl -v sns90_backup:/b postgres:18-alpine pg_basebackup -h db -U sns_repl -D /b/physical -X none -c fast 2>/dev/null; b=$(T); echo "physical	$(el $a $b) 秒"
docker run --rm -v sns90_storage-data:/s:ro -v sns90_backup:/b alpine tar cf /b/storage.tar -C /s .
docker run --rm -v sns90_backup:/b:ro -v sns90_archive:/a:ro alpine sh -c 'du -sm /b/logical /b/logical/* /b/physical /b/storage.tar /a'
# base の後の書き込みを足し、WAL も保管場所から写す（訓練で新しい db が /archive に書くので、分けておく）
python3 post.py 5 30 /dev/null
docker exec sns90-db-1 psql -U app -d sns -Atc "select count(*) from posts" > /tmp/day90-posts; echo "戻す前の投稿	$(cat /tmp/day90-posts)"
docker exec sns90-db-1 psql -U app -d sns -Atc "select pg_switch_wal()" >/dev/null; sleep 5
docker run --rm -v sns90_backup:/b -v sns90_archive:/a:ro alpine sh -c 'cp -a /a /b/wal; du -sm /b/wal'
