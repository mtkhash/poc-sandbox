#!/bin/sh
# day93 ステップ2: 秘密以外で、公開すると困る物を全部の履歴から探す。値そのものは出さない
set -eu
U=$(whoami); E=$(git config user.email)
n() { grep -c . || true; }
echo "作者のメール: author $(git log --all --format=%ae | grep -c "$E") / $(git rev-list --all --count)、ファイルの中 $(git log --all --format= -p -G"$E" | grep -c "$E" || true)"
echo "手元のパス: 一度でも $(git log --all --format= --name-only -G"/Users/$U" | sort -u | n) ファイル、今 $(git grep -l "/Users/$U" HEAD | n)"
gcloud projects list --format='value(projectId,projectNumber)' 2>/dev/null | while read id num; do
  echo "GCP(${#id}文字): ID 一度でも $(git log --all --format= --name-only -G"$id" | sort -u | n)・今 $(git grep -l "$id" HEAD | n)、番号 一度でも $(git log --all --format= --name-only -G"$num" | sort -u | n)・今 $(git grep -l "$num" HEAD | n)"
done
echo "run.app: 一度でも $(git log --all -p | grep -oE 'https://[a-z0-9.-]+run\.app' | n) 回、今 $(git grep -l 'run\.app' HEAD | n) ファイル"
P='仕事の構成|移行中の ?FastAPI|\.NET Framework'
echo "業務の記述: 今 $(git grep -lE "$P" HEAD | n) ファイル、コミット $(git log --all --format='%s%n%b' | grep -cE "$P|仕事（ASP" || true)"
