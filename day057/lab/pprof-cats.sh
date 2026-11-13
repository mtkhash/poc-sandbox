#!/bin/bash
# day57 ステップ3: CPU のプロファイルを、関数ごとの cum（その関数と、そこから呼んだ先の合計）で並べる
#   bash pprof-cats.sh out3/cpu-before.pb.gz   （products/sns/api の go.mod の go tool を使う）
P=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
cd "$(dirname "$0")/../../products/sns/api"
TOP=$(go tool pprof -top -cum -nodecount=400 "$P" 2>/dev/null)
echo "$TOP" | awk '/Total samples/ {print "全体\t" $6, $7, $8}'
row() { printf "%s\t" "$1"; echo "$TOP" | awk -v re="$2" '$6 ~ re {print $4, $5; f=1; exit} END {if (!f) print "-"}'; }
row "HTTP の1件の全体（conn.serve）" 'conn[)][.]serve$'
row "仕様での検査（ValidateRequest）" 'openapi3filter\.ValidateRequest$'
row "  うち検査器を作る（newJSONSchemaValidator）" 'newJSONSchemaValidator$'
row "トークンの世代の確認（checkNotRevoked）" 'checkNotRevoked$'
row "タイムラインの SQL（pg.(*Post).Timeline）" 'pg[.][(][*]Post[)][.]Timeline$'
row "応答の JSON（VisitGetTimelineResponse）" 'VisitGetTimelineResponse$'
row "書き込みの syscall（syscall.Write）" '^syscall\.Write$'
row "読み込みの syscall（syscall.Read）" '^syscall\.Read$'
row "GC（gcBgMarkWorker）" 'gcBgMarkWorker$'
row "確保（mallocgc）" '^runtime\.mallocgc$'
