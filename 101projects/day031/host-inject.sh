#!/bin/sh
# リセットの依頼を、Host・Origin を書き換えて BFF のフォーム（Server Action）に送る（day31 ステップ4）。
# 使い方: sh host-inject.sh <Host> （例: evil.example / localhost:8100）
host=$1
html=$(curl -s http://127.0.0.1:8100/reset)
set --
eval "$(printf '%s' "$html" | python3 -c '
import re, sys, html, shlex
f = re.search(r"<form[^>]*>(.*?)</form>", sys.stdin.read(), re.S).group(1)
for n, v in re.findall(r"<input type=\"hidden\" name=\"([^\"]+)\"(?: value=\"([^\"]*)\")?", f):
    print("set -- \"$@\" -F " + shlex.quote(n + "=" + html.unescape(v)))')"
curl -s -o /dev/null -w "Host: $host → %{http_code}\n" http://127.0.0.1:8100/reset -H "Host: $host" -H "Origin: http://$host" "$@" -F 'email=alice@example.test'
