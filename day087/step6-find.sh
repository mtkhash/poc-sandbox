#!/bin/sh
# day87 ステップ6: ~/Library 以下で、shell の名前か ID に当たる場所を探し、場所ごとのファイルの数と du -sk を出す
# 使い方: sh step6-find.sh electron|tauri
case "$1" in
  electron) pat='SNS Electron|dev\.mtkhash\.day87\.electron' ;;
  tauri) pat='SNS Tauri|dev\.mtkhash\.day87\.tauri|day87-tauri' ;;
esac
last=/nonexistent
/usr/bin/find "$HOME/Library" -maxdepth 3 2>/dev/null | grep -E "$pat" | grep -v '/Library/Taps/' | while read -r p; do
  # 親がもう一覧に出ていれば飛ばす（いちばん上の場所だけ数える）
  case "$p" in "$last"/*) continue ;; esac
  last="$p"
  n=$(find "$p" -type f 2>/dev/null | wc -l | tr -d ' ')
  k=$(du -sk "$p" 2>/dev/null | cut -f1)
  echo "| ${p#$HOME/} | $n | $k |"
done
