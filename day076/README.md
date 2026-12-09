# day76: 守りの残り（gitleaks を push の前に・依存の棚卸し・distroless と cosign・BFF からだと証明する）

アイデアメモの「セキュリティ・依存関係の管理」と、SNS の改善案の「イメージの残り」「BFF からの呼び出しだと証明する」。コードは [products/sns/](../products/sns/README.md) を直す。

1=gitleaks を push の前に、2=依存の棚卸し、3=distroless、4=cosign の署名、5=BFF からだと証明する、6=まとめと片付け

## ステータス

進行中

## ステップ1: gitleaks を push の前に（git のフックと Claude Code のフック）

day30 の gitleaks は CI で動くので、見つけた時には秘密はもう GitHub にある。手元の2か所で止める:

- **git のフック**: [.githooks/pre-commit](https://github.com/mtkhash/poc-sandbox/blob/day76/.githooks/pre-commit)（`gitleaks git --staged`）と [pre-push](https://github.com/mtkhash/poc-sandbox/blob/day76/.githooks/pre-push)（push する範囲を `--log-opts` で）。`.git/hooks` はリポジトリに入らないので、リポジトリに置いて clone ごとに `git config core.hooksPath .githooks` を打つ
- **Claude Code のフック**: [.claude/hooks/gitleaks-guard.sh](https://github.com/mtkhash/poc-sandbox/blob/day76/.claude/hooks/gitleaks-guard.sh)（PreToolUse、[settings.json](https://github.com/mtkhash/poc-sandbox/blob/day76/.claude/settings.json)）。Write・Edit は書く中身を `gitleaks stdin` で見る。Bash の `git commit`・`git push` は、フックを飛ばす書き方（`--no-verify`・`-n`・`core.hooksPath`）を断り、ステージした差分・push する範囲を見る

使い捨てのリポジトリ（push 先は手元の bare）に、day30 の [fake-tokens.py](../day030/lab/fake-tokens.py) の偽物 5 つを入れて試した。「人」はスクリプトを `sh` で動かして再現した（Claude のフックから見て、コマンドに `git commit` が出てこない）。

| # | 抜け道 | git のフック | Claude のフック |
|---|---|---|---|
| A | 人が普通に commit | **止めた**（pre-commit） | 見えない |
| B | 人が `commit --no-verify` → 普通に push | **止めた**（pre-push） | 見えない |
| C | Claude が普通に commit | **止めた**（pre-commit） | add と commit が別のコマンドなら**止めた**。`git add && git commit` の1行は素通り |
| D | Claude が `commit --no-verify` | （B と同じく pre-push） | **止めた**（文字列で） |
| E | Claude が Write で秘密を書く | 書く時は見えない（commit で止まる） | **止めた**（書く前） |
| F | 新しい clone で commit・push | 素通り（`core.hooksPath` が空） | 人は見えない。Claude なら**止めた** |
| G | `--no-verify` のコミットを `cherry-pick` | **止めた**（pre-push。cherry-pick は pre-commit を走らせない） | 見えない |
| H | 人が `commit --no-verify` → `push --no-verify` | 素通り | 見えない |
| 足し | `git -c core.hooksPath=/dev/null commit`（`--no-verify` を使わない） | 素通り | Claude が直に打てば止めた。人は見えない |
| 足し | Claude が Write でスクリプトを作り、`sh` で動かす（中で H） | 素通り | **素通り**（コマンドに `git commit` がない） |

- Claude のフックは、コマンドの前に**1回だけ**走る。`cp && git add && git commit` の1行では、走った時点でまだ何もステージされていない（C）
- コマンドの文字列で判定するので、両方向に外れる。誤検知: `git config core.hooksPath` と `git commit` を同じ行で打つ、`--no-verify` を含むスクリプトを heredoc で作る、を止めた。見逃し: スクリプトの中の commit、`cd` の行き先を読み違えると別のリポジトリを調べる（最初は macOS の sed で `\1` が効かず、`cd <場所> &&` の行き先が空になり、セッションの場所（101projects）を調べて通していた）
- Bash の**出力**は誰も見ない。偽物のトークンを `sed -n` で表示すると、そのまま Claude の文脈に入った（その後の Write は止まった）
- 待ち時間（このリポジトリ）: pre-commit・pre-push 0.03〜0.04 秒、Claude のフック 0.03 秒（Bash 1回ごと）、全履歴（1,074 コミット）1.85 秒

| 問い | 選んだ予想 | Claude の予想 | 結果 |
|---|---|---|---|
| A〜H で止める数が多いのは | Claude のフック | git のフック | **git のフック**（5 と 3。C は書き方しだい） |
| 両方を合わせても残る抜け道（A〜H） | 3つ以上 | 2つ | **2つ**（F・H）。足しの2つを入れると 10 のうち 4 |

git のフックは「誰が打っても git が走らせる」ので、人と Claude の両方を、pre-push まで含めて止める。Claude のフックが勝つのは、**書く前（E）と、フックの入っていない clone（F の Claude）**だけ。どちらも、自分で飛ばす人（H）と、文字列に出てこない実行（スクリプト）は止められない。それを止めるのは、飛ばせない CI か GitHub の push protection（private では有料。day30）で、手元の2つは「うっかり」を早く止める役。
