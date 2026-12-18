#!/bin/sh
# day93 ステップ5: 使い捨ての public リポジトリで、Ruleset と、書き換えた後に元のコミットが残るかを試す。
# 作者は偽物（before@example.com）。最後に private に戻す（消すのは Settings から手で。gh のトークンに delete_repo がないため）
set -eu
REPO=mtkhash/d93-lab
W=${TMPDIR:-/tmp}/d93-step5; rm -rf "$W"; mkdir -p "$W"; cd "$W"
git init -q -b main; git config user.name before; git config user.email before@example.com
echo "# d93-lab" > README.md; git add .; git commit -qm init
gh repo create $REPO --public --source . --push
gh api repos/$REPO --jq .security_and_analysis              # public は secret scanning・push protection が既定で enabled
git switch -qc feature; echo a > a.txt; git add .; git commit -qm "feature: a"; git push -q -u origin feature
PR=$(git rev-parse HEAD); gh pr create --title feature --body test --base main --head feature; gh pr merge 1 --merge
git switch -q main; git pull -q; MERGE=$(git rev-parse HEAD)
RID=$(gh api -X POST repos/$REPO/rulesets --jq .id --input - <<'J'
{"name":"main","target":"branch","enforcement":"active","conditions":{"ref_name":{"include":["~DEFAULT_BRANCH"],"exclude":[]}},
 "bypass_actors":[],"rules":[{"type":"deletion"},{"type":"non_fast_forward"},{"type":"pull_request","parameters":{"required_approving_review_count":0,"dismiss_stale_reviews_on_push":false,"require_code_owner_review":false,"require_last_push_approval":false,"required_review_thread_resolution":false}}]}
J
)
echo direct > b.txt; git add .; git commit -qm direct; git push origin main || true   # 持ち主でも断られる
git reset -q --hard HEAD~2; git push -f origin main || true                         # force push も断られる
git reset -q --hard origin/main
gh api -X PUT repos/$REPO/rulesets/$RID -f enforcement=disabled
echo "<after@example.com> <before@example.com>" > ../mailmap; git filter-repo --force --quiet --mailmap ../mailmap
git remote add origin https://github.com/$REPO.git; git push -f origin main; git push origin --delete feature
gh api -X PUT repos/$REPO/rulesets/$RID -f enforcement=active
for s in $PR $MERGE; do curl -s -o /dev/null -w "$s %{http_code}\n" https://github.com/$REPO/commit/$s; curl -s https://github.com/$REPO/commit/$s.patch | grep -m1 '^From:'; done
gh api repos/$REPO/git/matching-refs/pull --jq '.[] | "\(.ref) \(.object.sha)"'
gh repo edit $REPO --visibility private --accept-visibility-change-consequences
