#!/bin/sh
# day88 ステップ3: /v2 に Cache-Control: no-store を付けた後、URLSession の Cache.db に /v2 の行が増えていないか
# ステップ2で残った /v2/me の行はそのまま。ステップ3で呼ぶ /v2/timeline・/v2/posts の行がなければ、no-store が効いている
set -u
SIM=${SIM:-47026C1E-6D3B-4A8E-A31A-55AF86907A9E}
X() { DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcrun simctl "$@"; }
for b in dev.example.snsswift dev.example.snsrn; do
  C="$(X get_app_container $SIM $b data)/Library/Caches/$b/Cache.db"
  echo "$b:"
  [ -f "$C" ] || { echo "  Cache.db なし"; continue; }
  sqlite3 "$C" "SELECT time_stamp, request_key FROM cfurl_cache_response WHERE request_key LIKE '%/v2/%' ORDER BY time_stamp" | sed 's/^/  /'
  echo "  /v2 の行: $(sqlite3 "$C" "SELECT count(*) FROM cfurl_cache_response WHERE request_key LIKE '%/v2/%'")（うち timeline・posts: $(sqlite3 "$C" "SELECT count(*) FROM cfurl_cache_response WHERE request_key LIKE '%/v2/timeline%' OR request_key LIKE '%/v2/posts%'")）"
done
