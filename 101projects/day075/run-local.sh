#!/usr/bin/env bash
# day75 ステップ1: 本物向けに書いた定義を、手元の再現の道具でそのまま流す（act・gitlab-ci-local）
# 道具の側の引数（ランナーのイメージ・privileged）は付けるが、定義のファイルは書き換えない
set -u
cd "$(dirname "$0")/.."
out=day075/out
mkdir -p "$out"

run() {
  local name=$1; shift
  local t0=$(date +%s)
  "$@" >"$out/$name.log" 2>&1
  local rc=$?
  echo "$name rc=$rc sec=$(( $(date +%s) - t0 ))" | tee -a "$out/summary.txt"
}

# act: ubuntu-24.04 を、act の作者が用意した Ubuntu のイメージに読み替える
run act act -W day075/ci/github-actions.yml push \
  -P ubuntu-24.04=catthehacker/ubuntu:act-24.04

# gitlab-ci-local: build の dind のために --privileged（GitLab のランナーの設定にあたる）
run gitlab-ci-local npx -y gitlab-ci-local@4.77.1 --file day075/ci/.gitlab-ci.yml --privileged
