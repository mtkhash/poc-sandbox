#!/bin/bash
# Claude Code の PreToolUse フック（day76 ステップ1）。exit 2 で道具の実行を止め、標準エラーを Claude に返す
#  - Write・Edit: ファイルに書く前に、書く中身を gitleaks stdin で見る
#  - Bash の git commit: フックを飛ばす書き方（--no-verify・-n・core.hooksPath）を断り、ステージした差分を見る
#  - Bash の git push: --no-verify を断り、push するコミットを見る
in=$(cat)
tool=$(jq -r .tool_name <<<"$in")
root=$(git -C "$(jq -r .cwd <<<"$in")" rev-parse --show-toplevel 2>/dev/null)
conf=(); [ -f "$root/.gitleaks.toml" ] && conf=(--config "$root/.gitleaks.toml")
block() { echo "gitleaks-guard: $1" >&2; exit 2; }

case "$tool" in
  Write|Edit|MultiEdit)
    body=$(jq -r '[.tool_input.content, .tool_input.new_string, (.tool_input.edits[]?.new_string)] | map(select(. != null)) | join("\n")' <<<"$in")
    if ! printf '%s' "$body" | gitleaks stdin "${conf[@]}" --redact --no-banner --log-level=warn >/dev/null 2>&1; then
      block "$(jq -r .tool_input.file_path <<<"$in") に書く中身に、秘密の形の文字列がある。書かない"
    fi ;;
  Bash)
    cmd=$(jq -r .tool_input.command <<<"$in")
    grep -qE '\bgit\b' <<<"$cmd" || exit 0
    # 「cd <dir> &&」で始まれば、その中で見る。なければセッションの場所
    # （macOS の sed は -E の後方参照が効かないので、取り出してから空白と引用符を落とす）
    dir=$(sed -nE 's/^[[:space:]]*cd[[:space:]]+([^&;]+)(&&|;).*/\1/p' <<<"$cmd" | sed -E 's/[[:space:]]+$//; s/^"(.*)"$/\1/')
    [ -z "$dir" ] && dir=$(jq -r .cwd <<<"$in")
    if grep -qE '\bgit\b.*\bcommit\b' <<<"$cmd"; then
      grep -qE -- '--no-verify|(^|[[:space:]])-[a-zA-Z]*n[a-zA-Z]*([[:space:]]|$)|core\.hooksPath' <<<"$cmd" && block "commit でフックを飛ばす書き方は使わない"
      # commit -a はまだステージしていない変更も入るので、作業ツリーの変更も見る
      gitleaks git --staged "${conf[@]}" --redact --no-banner --log-level=warn "$dir" >&2 || block "ステージした差分に秘密がある"
      if grep -qE -- '(^|[[:space:]])(-a|--all|-[a-zA-Z]*a[a-zA-Z]*)([[:space:]]|$)' <<<"$cmd"; then
        gitleaks git --pre-commit "${conf[@]}" --redact --no-banner --log-level=warn "$dir" >&2 || block "commit -a で入る変更に秘密がある"
      fi
    fi
    if grep -qE '\bgit\b.*\bpush\b' <<<"$cmd"; then
      grep -qE -- '--no-verify|core\.hooksPath' <<<"$cmd" && block "push でフックを飛ばす書き方は使わない"
      gitleaks git --log-opts="HEAD --not --remotes" "${conf[@]}" --redact --no-banner --log-level=warn "$dir" >&2 || block "push するコミットに秘密がある"
    fi ;;
esac
exit 0
