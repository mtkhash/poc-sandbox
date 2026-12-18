#!/usr/bin/env bash
# day75 ステップ5: Dev Container の初めての up の時間と、go test を Mac で直接・コンテナの中で比べる
set -uo pipefail
cd "$(dirname "$0")/.."
ws=products/sns
dc() { npx -y @devcontainers/cli@0.92.0 "$@"; }
t() { local s=$(date +%s.%N 2>/dev/null || python3 -c 'import time;print(time.time())'); "$@" >/dev/null 2>&1; local rc=$?; python3 -c "import time;print(f'{time.time()-$s:.1f}s rc=$rc')"; }
now() { python3 -c 'import time;print(time.time())'; }
el() { python3 -c "import time;print(f'{time.time()-$1:.1f}')"; }

s=$(now); dc up --workspace-folder $ws >day075/out/devcontainer-up.log 2>&1; echo "up(初回) $(el $s)s rc=$?"
s=$(now); dc up --workspace-folder $ws >/dev/null 2>&1; echo "up(2回目・既にある) $(el $s)s"

echo "Go の版: Mac=$(go version | awk '{print $3}') コンテナ=$(dc exec --workspace-folder $ws go version 2>/dev/null | awk '{print $3}')"

envs="TEST_DATABASE_URL=postgres://app:app@127.0.0.1:5436/sns TEST_ACCOUNT_DATABASE_URL=postgres://sns_account:sns_account@127.0.0.1:5436/sns TEST_SOCIAL_DATABASE_URL=postgres://sns_social:sns_social@127.0.0.1:5436/sns"
for i in 1 2 3; do
  s=$(now); (cd $ws/api && env $envs go test -count=1 ./... >/dev/null 2>&1); echo "Mac go test #$i $(el $s)s rc=$?"
done
for i in 1 2 3; do
  s=$(now); dc exec --workspace-folder $ws bash -lc 'cd api && go test -count=1 ./...' >day075/out/devcontainer-test-$i.log 2>&1; echo "コンテナ go test #$i $(el $s)s rc=$?"
done
