# day46: Claude Code のカスタマイズ

## ステータス

完了

フック・スキル・サブエージェント・スラッシュコマンドを `lab/.claude/` に置き、`claude -p --output-format stream-json` で動かして、効き方と落とし穴を数字で確かめる。リポジトリのルートの `.claude/` は触らない。使い捨ての実験なので `day046/` の中に置く。

## まとめ

```
フック           : ハーネスが必ず動かす。exit 2 だけが「止める／続けさせる」
スキル・子のエージェント : 使うかどうかはモデルが決める
場所の制限       : どれも権限（Edit(./**) など）の側でかけないと閉じない
```

| | 誰が判断するか | 効き方 | 落とし穴 |
|---|---|---|---|
| `PreToolUse` フック | ハーネス | exit 2 で止め、stderr がモデルに届く。1回 16〜26 ms | exit 1 は素通し。文字列の照合は `rm -r`・`find -delete` で抜ける |
| `Stop` フック | ハーネス | exit 2 で続けさせる | 毎回 2 だと9回連続で打ち切り。`stop_hook_active` を見れば2ターン |
| `PostToolUse` フック | ハーネス | 実行の後に一言添える。`go test` 1回 0.7秒 | 編集は戻らない。モデルも自分でテストを回し二重になった |
| スキル | モデル（description） | 置くだけで +7〜39 トークン、呼ぶと本文 +3,095 | 小さなフォルダーでは description に関係なく `SKILL.md` を `cat` で読む |
| スラッシュコマンド | 人 | `/名前` で本文が1回目の入力に入る | `commands/` とスキルは同じ一覧に並ぶ |
| サブエージェント | モデル | 本体の入力 36k → 27k | 裏で動いて時間は2倍。Haiku は4倍で、関係のない day を9本混ぜた |

フックがなくても既定の権限で `rm` は止まるので、フックが要るのは許可を広げた時の最後の関門。`--allowedTools Write`・`Read`・`Glob` は作業フォルダーの外にも届き、実験ではモデルが git のルートに本物の `day047/README.md` を作り、子のエージェントが本物のリポジトリを読んだ。実験はリポジトリの外で、書き込みは `Edit(./**)` に絞って動かす。全体で `claude -p` を 55回、$4.47 かかった。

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

## ステップ2: フックの落とし穴

**(a) `Stop` の無限ループ**: [lab-stop/.claude/hooks/stop.sh](lab-stop/.claude/hooks/stop.sh) は、毎回 `exit 2`（「まだ終わらないで。もう一度確かめて」）を返す。`CHECK_ACTIVE=1` の時だけ、`stop_hook_active` が true なら通す。安全のため 15回目では必ず通す。「17 × 23 は」と頼んだ（[step2a.sh](step2a.sh)）。

| | 予想 | 結果 |
|---|---|---|
| 見ない・`--max-turns 10` | 10ターンで打ち切り | フック 9回で Claude Code が打ち切り。10ターン・26秒・$0.10 |
| 見ない・上限なし | — | フック 13回（9回連続を2度目に満たして打ち切り）。17ターン・38秒・$0.11 |
| `stop_hook_active` を見る | +1〜2ターン | フック 2回・2ターン・10秒・$0.05 |

- Claude Code に上限がある。止められるのが **9回連続**になると `A hook blocked the turn from ending 9 consecutive times — overriding and ending turn` と出して終わる（`CLAUDE_CODE_STOP_HOOK_BLOCK_CAP` で変えられる）。ツールを1回挟むと連続が途切れるので、上限なしの回はフックが 13回動いた
- 止められたモデルは、検算の方法を毎回変えて「391」を言い直した（9を法とする検算・11を法とする検算まで）。上限なしの回では、`cat` でフックの中身を読もうとし（変数入りのコマンドは `permission_denied`）、`Read` で読み直して「15回目まで止め続ける仕様です」と見抜いた。フックの中身はモデルから読める
- `stop_hook_active` は1回目だけ false、続けている間はずっと true。これを見て通すだけで「1回だけ確かめ直させる」になる

**(b) `PostToolUse` でテスト**: Go の `calc` パッケージ（`Add` だけ）に、`Sub(3, 5) == 2`（差の絶対値）を期待するテストを先に置いた。[lab-test/.claude/hooks/gotest.sh](lab-test/.claude/hooks/gotest.sh) は `Edit|Write` の後に `go test ./...` を回し、落ちたら exit 2 で出力を渡す。「`Sub` を `a - b` で足して」と頼んだ（[step2b.sh](step2b.sh)）。

| | 予想 | 結果 |
|---|---|---|
| exit 2 の時、編集は | 元に戻らない | 戻らない（`Sub` は `a - b` のまま残った） |
| フック1回の時間 | 0.5〜1秒 | 688〜753 ms（キャッシュを消して） |
| 編集の回数 | 2回 | フックあり・なしとも `Edit` 1回。テストは書かなかった（既にあった） |
| モデルが自分で `go test` を回すか | 半々 | フックあり 2回とも回した（二重）。なしも回した |
| 落ちた時の動き | 直しに行く | 3回とも直さず、「実装とテストのどちらに合わせるか」を聞いて止まった |
| 1回の実行 | — | 6ターン・13〜14秒・$0.06（フックの有無で差なし） |

- `PostToolUse` はもう実行した後なので、exit 2 は「止める」ではなく「結果に一言添える」。モデルは「フックも同じ失敗を報告しています」と書き、フックの出力は読んでいた
- 仕様（指示）とテストが食い違うと、フックで知らせても勝手にどちらかを書き換えず、人に聞いた。テストにコメント「仕様と食い違うテスト（day46 ステップ2）」を残したので、モデルはそれも読んで判断に使った（実験の意図が漏れた）
- 編集のたびに 0.7秒。編集が多い作業や重いテストでは、毎回の全テストより、`Stop` で1回だけ回すか、変わったパッケージだけにする方が安い

## ステップ3: スキルとスラッシュコマンド

[lab-skill/variants/](lab-skill/variants/) に「新しい day を始める」スキルを3通り置いた。本文は手順と雛形に AGENTS.md を足して 8.3KB。`specific` は description を「新しい dayNNN/ を始める時に使う。…」、`vague` は名前 `tips`・description「便利な手順」、`manual` は `specific` に `disable-model-invocation: true`。旧来の [commands/hello.md](lab-skill/.claude/commands/hello.md) も置いた（[step3.sh](step3.sh)）。

初めはリポジトリの中の `lab-skill/` で動かしたが、モデルが `cd` で git のルートに出て、本物の `day047/README.md` を `Write` で作った（消した）。`Bash` は作業フォルダーの外で `needs approval` になるが、`--allowedTools Write` は場所を絞らない。リポジトリの外に `git init` したフォルダーへ複製し、`Edit(./**)` に絞って測り直した。

```sh
LAB_DIR=<リポジトリの外> ./step3.sh inv-specific-1 specific "次の day を始めてください。題材は「2相コミット」です。"
```

| | 予想 | 結果 |
|---|---|---|
| 置いただけの入力の増え方 | +50〜100 | `specific` +39・`vague` +7（同じ基準の回で） |
| 呼んだ後 | +3,000 前後 | +3,095（本文は呼んだ時に初めて入る） |
| `specific` で「次の day を始めて」 | 3回とも呼ぶ | 3回とも `Skill` を呼び、雛形どおり |
| `vague` | 0〜1回 | 0回。ただし3回とも雛形どおり |
| `manual`（`disable-model-invocation`） | 呼べない | 0回。ただし3回とも雛形どおり |
| スキルなし | — | 3回とも雛形と違う形（`## 2相コミット (Two-Phase Commit)` など） |
| `-p "/new-day 2相コミット"`（`manual`） | 動く | 動いた。1回目の入力が +3,020 |
| `-p "/hello 世界"`（commands） | 動く | `hello from command`。`init` の `slash_commands` にスキルと並ぶ |
| 1回の実行 | — | 4〜8ターン・$0.05〜0.12 |

- 基準の入力は回ごとに 22.7k・24.2k・28.8k と揺れた（組み込みのスキル・ツールの出入り）。差は同じ基準の回どうしで見た
- `vague`・`manual` が雛形どおりだったのは、モデルが最初に `ls`・`find` で周りを見て、`.claude/skills/*/SKILL.md` を**普通のファイルとして `cat` で読んだ**から。小さなフォルダーでは description に関係なく見つかる。`disable-model-invocation` は `Skill` ツールで呼べなくするだけで、ファイルは隠さない
- description が効くのは、モデルが周りを探さずに決める時（大きなリポジトリ・最初の1手）。言い換えると、description は「いつ使うか」を書く所で、`specific` は1手目で `Skill` を呼んだ

## ステップ4: サブエージェント

リポジトリの外に `day001〜045/README.md` を複製し、[researcher.md](lab-agent/.claude/agents/researcher.md)（`tools: Read, Grep, Glob`）を置いた。本体も `Read,Grep,Glob` だけにした（[step4.sh](step4.sh)）。大きな問いは「PostgreSQL を使った day を全部挙げ、何に使ったかを1行で」。README に `postgres` の字がある day（23本）を正解の基準にした。小さな問いは「day045 の題は」。

```sh
LAB_DIR=<リポジトリの外> ./step4.sh big-same same "<問い> 調べ物は researcher サブエージェントに任せてください。"
```

| | 本体だけ | 子（Sonnet） | 子（Haiku） |
|---|---|---|---|
| 本体の最後の入力（予想） | 80〜100k | 25〜30k | 25〜30k |
| 本体の最後の入力（結果） | 36.4k | 26.7k | 26.8k |
| 道具 | 本体 `Grep` 1回 | 子 `Grep` 1・`Read` 1 | 子 `Glob` 2・`Grep` 4・`Read` 2 |
| 時間 | 18秒 | 37秒 | 79秒 |
| 費用 | $0.10 | $0.14 | $0.08（Haiku 分 $0.013） |
| 23本のうち挙げた | 22（day28 漏れ） | 23 | 23 |
| `postgres` の字がない day を挙げた | 1 | 2 | 9 |

小さな問いは、本体だけが 10秒・$0.04（キャッシュが冷えた1回目は 14秒・$0.16）、子に任せると 15秒・$0.06。

- 本体は README を1本ずつ読まず、`Grep` 1回で該当の行だけを取ったので、36k で済んだ。膨らむと見たのは外れで、差は 10k 弱
- 子は**裏で**動く。本体は「任せました。届いたら報告します」で一度終わり（`result` が2つ出る）、子の終了の通知で起きて答えた。その分、時間は本体だけの2倍。Haiku は道具を多く使って4倍かかり、関係のない day を9本混ぜた。費用は安いが、確かめ直す手間が増える
- 費用は、基準の入力の揺れとキャッシュ（書き込み 12.5k・読み 78k など）で回ごとに4倍変わる。$0.01 単位の差は1回では言えない
- 小さな問いで、子は `Glob` の `path` に本物のリポジトリ（`.../Projects/101projects`）を指定して、そちらの `day045/README.md` を読んだ。外に複製したフォルダーの名前（スクラッチパッドの `-Users-…-101projects`）に元の場所が入っていた。`Read`・`Glob` は場所を絞らないので、read-only でも「読む範囲」は閉じていない
- 線引き: 1〜2回の検索で済む調べ物は本体がやる方が速く安い。子に任せる価値は、本体のコンテキストを残したい長い作業の途中で、何十本も読む調べ物をする時

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 終了コードで止められるか | 止めるのは exit 2 だけ。exit 1 は警告もモデルに届かず実行された |
| フックに渡る JSON | 11項目。`tool_input.description` はモデルが書いた説明 |
| 無限ループ | `Stop` が毎回 exit 2 でも、9回連続で Claude Code が打ち切った |
| コミットの前のテスト | `PostToolUse` で回せるが、毎回 0.7秒・二重。`Stop` で1回の方が安い |
| description で読み込まれる時が変わるか | 具体的なら 3/3 で `Skill` を呼ぶ。曖昧なら 0/3 だが、ファイルを直接読んで結果は同じ |
| サブエージェントと本体の線引き | 1〜2回の検索なら本体が速く安い。子は本体の文脈を残したい長い作業の時 |
| コンテキストの消費 | スキルは置くだけなら数十トークン。子に任せると本体は 10k 弱少ない |

## 後片付け

実験のセッションの記録（`~/.claude/projects/` の `-day046-lab*` と、スクラッチパッドの `lab-skill`・`lab-agent` の分）と、リポジトリの外に複製したフォルダーを消した。`*/logs/`・`logs-step3/` は `.gitignore` で残さない。リポジトリの中で動かした時に作られた `day047/` も消した。
