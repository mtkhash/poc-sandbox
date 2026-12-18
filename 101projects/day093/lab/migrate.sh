#!/bin/sh
# 101projects → 新しいリポジトリへの移し替え（手元の複製だけで作る。push はしない）
# 使い方: migrate.sh <元のリポジトリ> <main にする枝> <新しい名前> <作業ディレクトリ>
set -eu
SRC=$1; BR=$2; NEW=$3; W=$4
PERSONAL=$(git -C "$SRC" log -1 --format=%ae a9e93f6)   # day93 の最初のコミット（個人のアドレスで作った物）
NOREPLY="56595949+mtkhash@users.noreply.github.com"
U=$(whoami)
rm -rf "$W/repo"; mkdir -p "$W"
git clone -q --mirror "$SRC" "$W/repo"; cd "$W/repo"
# main にする枝とタグだけを残す（PR の ref・Claude Code のチェックポイント・他の枝は持っていかない）
git update-ref refs/heads/main "refs/heads/$BR"
git for-each-ref --format='%(refname)' | grep -vE '^refs/(heads/main|tags/)' | while read r; do git update-ref -d "$r"; done
echo "<$NOREPLY> <$PERSONAL>" > ../mailmap
{ echo "/Users/$U==>~"
  echo "github.com/mtkhash/101projects==>github.com/mtkhash/$NEW"
  gcloud projects list --format='value(projectId,projectNumber)' | awk '{print $1"==><project>"; print $2"==><number>"}'; } > ../replace.txt
# コミットのメッセージの #N は、新しいリポジトリでは別の Issue につながるので「PR N」にする
printf 'regex:(^|[^A-Za-z0-9/&])#([0-9]+)==>\\1PR \\2\n' > ../replace-msg.txt
git filter-repo --force --quiet --mailmap ../mailmap --replace-text ../replace.txt --replace-message ../replace-msg.txt \
  --path day027/node_modules --path day038/node_modules --invert-paths
git remote remove origin 2>/dev/null || true
