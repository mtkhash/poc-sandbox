#!/bin/sh
# day73 ステップ1: 「コマンドを打ってから、新しい版の応答が返るまで」を測る。
#   ./step1.sh workers v2   … wrangler deploy → 新しい版が返るまで
#   ./step1.sh cloudrun v2  … docker build → push → gcloud run deploy → 新しい版が返るまで
set -eu
cd "$(dirname "$0")"
target=$1; v=$2
PROJECT=$(gcloud config get-value project 2>/dev/null)
REGION=asia-northeast1
IMAGE=$REGION-docker.pkg.dev/$PROJECT/day73/edge-run:$v
now() { python3 -c 'import time; print(time.time())'; }
wait_version() { # 新しい版が返るまで 0.2 秒おきに叩く
  until curl -s "$1/" | grep -q "\"version\":\"$v\""; do sleep 0.2; done
}
t0=$(now)
if [ "$target" = workers ]; then
  (cd worker && npx wrangler deploy --var VERSION:$v >/dev/null 2>&1)
  t1=$(now); t2=$t1
  url=$(cat logs/workers-url)
else
  docker buildx build --platform linux/amd64 --build-arg VERSION=$v -t "$IMAGE" --push run >/dev/null 2>&1
  t1=$(now)
  gcloud run deploy day73-edge --image "$IMAGE" --region $REGION --allow-unauthenticated \
    --max-instances 1 --set-env-vars REGION=$REGION --quiet >/dev/null 2>&1
  t2=$(now)
  url=$(cat logs/cloudrun-url)
fi
wait_version "$url"
t3=$(now)
python3 -c "print(f'$target $v ビルドとpush={$t1-$t0:.1f}s デプロイ={$t2-$t1:.1f}s 返るまで={$t3-$t2:.1f}s 合計={$t3-$t0:.1f}s')" | tee -a logs/step1.txt
