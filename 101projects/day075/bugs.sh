#!/usr/bin/env bash
# day75 ステップ4: API にわざと壊れを1つずつ入れ、go test と Postman のどちらが見つけるかを見る。終わると必ず元に戻す
#   day075/bugs.sh none likes deprecation limit
set -uo pipefail
cd "$(dirname "$0")/.."
sns=products/sns
out=day075/out/bugs; mkdir -p "$out"
files=("$sns/api/internal/social/internal/adapter/pg/post.go" "$sns/api/versions.go" "$sns/api/oapi/v2.yaml" "$sns/api/internal/social/internal/adapter/httpapi/post.go")
restore() { git restore -- "${files[@]}"; }
trap restore EXIT

apply() {
  case $1 in
    none) ;;
    # 1. いいねの数を数え違える（常に 0）
    likes) sed -i '' 's/(SELECT count(\*) FROM likes l WHERE l.post_id = p.id)/(SELECT count(*) FROM likes l WHERE l.post_id = p.id AND false)/' "${files[0]}" ;;
    # 2. v1 の Deprecation のヘッダーを付け忘れる
    #    （行を消すと strconv が使われずにコンパイルが通らないので、名前を書き違える）
    deprecation) sed -i '' 's/h.Set("Deprecation"/h.Set("X-Deprecation"/' "${files[1]}" ;;
    # 3. limit の上限を仕様で緩め、ハンドラーで 50 に丸める（51 が 400 でなく 200 になる）
    limit) sed -i '' 's/^        maximum: 50$/        maximum: 100/' "${files[2]}"
           sed -i '' 's/^\(\t\t\)n = \*limit$/\1n = min(*limit, 50)/' "${files[3]}" ;;
  esac
}

for bug in "$@"; do
  restore; apply "$bug"
  echo "== $bug: $(git diff --stat -- "${files[@]}" | tail -1)"
  t0=$(date +%s)
  (cd $sns/api && TEST_DATABASE_URL=postgres://app:app@127.0.0.1:5436/sns TEST_ACCOUNT_DATABASE_URL=postgres://sns_account:sns_account@127.0.0.1:5436/sns TEST_SOCIAL_DATABASE_URL=postgres://sns_social:sns_social@127.0.0.1:5436/sns go test -count=1 ./... >"../../../$out/$bug-gotest.log" 2>&1)
  gt=$?; t1=$(date +%s)
  (cd $sns && docker compose up -d --build api >/dev/null 2>&1)
  t2=$(date +%s)
  day075/postman-run.sh >"$out/$bug-postman.log" 2>&1
  pm=$?; t3=$(date +%s)
  fails=$(grep -cE '^\s+[0-9]+\. ' "$out/$bug-postman.log" || true)
  echo "$bug gotest_rc=$gt gotest_sec=$((t1-t0)) api_up_sec=$((t2-t1)) postman_rc=$pm postman_sec=$((t3-t2)) postman_fail_lines=$fails" | tee -a "$out/summary.txt"
done
