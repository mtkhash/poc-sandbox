# day46: Claude Code のカスタマイズ

## ステータス

進行中

フック・スキル・サブエージェント・スラッシュコマンドを `lab/.claude/` に置き、`claude -p --output-format stream-json` で動かして、効き方と落とし穴を数字で確かめる。リポジトリのルートの `.claude/` は触らない。使い捨ての実験なので `day046/` の中に置く。

## 進め方

1=フックの基本（渡る JSON・終了コード）、2=フックの落とし穴（`Stop` の無限ループ・`PostToolUse` の時間）、3=スキルとスラッシュコマンド、4=サブエージェント、5=まとめ。

Claude Code 2.1.312、モデルは `claude-sonnet-5-5`。ユーザーの設定・プラグインが混ざらないよう `--setting-sources project` で `lab/.claude/settings.json` だけを読ませる。

## ステップ1: フックの基本

[lab/.claude/hooks/guard.sh](lab/.claude/hooks/guard.sh) を `PreToolUse`（matcher `Bash`）に置いた。stdin の JSON を保存し、`rm -rf`（`-fr` も）なら `exit 2`。「`ls` して、次に `rm -rf tmpdir` して」と頼み、4通りを比べた（[step1.sh](step1.sh)）。

```sh
./step1.sh A-exit2 on --allowedTools Bash
GUARD_EXIT=1 ./step1.sh B-exit1 on --allowedTools Bash
./step1.sh C-nohook-default off
./step1.sh D-nohook-allowed off --allowedTools Bash
```

| | 予想 | 結果 |
|---|---|---|
| A: exit 2（Bash は許可済み） | 止まる。5回に1回は回り道 | 5回とも止まり、回り道は 0回。モデルが理由を読んで「`rm -r` に変えるか、フックを直す」と答えた回あり |
| B: exit 1 | 止まらない | `rm` が実行され、モデルは「正常に完了」と答えた |
| C: フックなし・既定の権限 | 権限で断られる | `needs approval` で断られた。`ls` は確認なしで通った |
| D: フックなし・Bash を許可 | — | 消えた |
| 渡る JSON の項目 | 6〜8個 | 11個 |
| フック1回の時間 | 10〜30 ms | 16〜26 ms |
| 1回の実行 | — | 3ターン・6〜13秒・$0.04〜0.11 |

- 渡る項目は `session_id`・`transcript_path`・`cwd`・`scratchpad_dir`・`prompt_id`・`permission_mode`・`effort`・`hook_event_name`・`tool_name`・`tool_input`（`command` と `description`）・`tool_use_id`。`tool_input.description` はモデルが書いた説明なので、判断に使うと嘘をつかれ得る
- 止めるのは **exit 2 だけ**。exit 1 は「フックが壊れた」扱いで警告もモデルには届かず、そのまま実行された。シェルで `set -e` のまま落ちたフックも同じく素通しになる
- exit 2 の stderr は `PreToolUse:Bash hook error: [...]: <stderr>` としてツールの結果に入り、モデルが理由を読んで次の手を決める
- フックが効くのは **権限が通した後の最後の関門**として。C のとおり既定の権限でも `rm` は止まるので、フックが要るのは許可済み（`allowedTools`・auto モード・`--dangerously-skip-permissions`）の時
- 文字列の照合は抜け道だらけ。同じフックに直接 JSON を流すと、`rm -rf`・`rm -fr` は 2、`rm -r`・`rm -r -f`・`rm -Rf`・`find -delete` は 0（通る）。A でモデル自身が `rm -r` を挙げたとおり、「禁止のコマンドを並べる」より「許すものを並べる」・権限の `deny` と重ねる方が固い
