#!/bin/sh
# day93 ステップ3: 本物には触らず、mirror の clone に git filter-repo をかけて、書き換えで何が変わるかを数える
set -eu
R=$(git rev-parse --show-toplevel); E=$(git config user.email); U=$(whoami)
W=${TMPDIR:-/tmp}/d93-step3; rm -rf "$W"; mkdir -p "$W"; cd "$W"
git clone -q --mirror "$R" before; git clone -q --mirror "$R" after
# mailmap は「<正しいメール> <コミットのメール>」。<> を付けないと名前として読まれ、メールは変わらない
echo "<56595949+mtkhash@users.noreply.github.com> <$E>" > mailmap
{ echo "/Users/$U==><home>"
  gcloud projects list --format='value(projectId,projectNumber)' | awk '{print $1"==><project>"; print $2"==><number>"}'; } > replace.txt
(cd after && git filter-repo --force --quiet --mailmap ../mailmap --replace-text ../replace.txt \
  --path day027/node_modules --path day038/node_modules --invert-paths)
awk 'NR>1{ if($1==$2) s++; else c++ } END{print "ハッシュ: 同じ",s+0,"変わった",c+0}' after/filter-repo/commit-map
for r in before after; do
  echo "$r: commits $(git -C $r rev-list --all --count) refs $(git -C $r for-each-ref | wc -l) size $(du -sh $r | cut -f1) 個人のメール $(git -C $r log --all --format=%ae | grep -c "$E" || true)"
done
# 今の設定のまま gitleaks。.gitleaksignore はコミットのハッシュで指しているので、書き換えると外れる
git -C before show HEAD:.gitleaks.toml > conf.toml; git -C before show HEAD:.gitleaksignore > ignore.txt
for r in before after; do (cd $r && gitleaks git . --log-opts=--all --config ../conf.toml --gitleaks-ignore-path ../ignore.txt --no-banner 2>&1 | tail -1) || true; done
