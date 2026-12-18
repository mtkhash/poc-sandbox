# day93 公開の前の検査

private の 101projects を公開する前に、履歴全体に残っている秘密と個人情報・業務の記述を探し、見つけた物の始末（無効化と履歴の書き換え）を比べる。LICENSE・`SECURITY.md` を置き、公開すると使えるようになる設定（Rulesets・secret scanning・CodeQL）を試す。公開そのものはしない。

ステップ: 1=秘密の検査、2=秘密以外の公開で困るもの、3=見つけた物の始末、4=LICENSE と SECURITY.md、5=公開で変わる設定、6=まとめ

## ステータス

進行中

## ステップ1: 秘密の検査（gitleaks と trufflehog）

除く設定（`.gitleaks.toml`・`.gitleaksignore`）なしで、全部の履歴を 2 つの道具で調べた（[step1.sh](lab/step1.sh)）。コミットは全部の ref で 1,371、HEAD から辿れるのが 1,265、そのうちマージを除いた 973 を gitleaks が読んだ。

| | gitleaks 8.30.1 | trufflehog 3.100.2 |
|---|---|---|
| 件数 | 37 | 54 |
| 規則 | generic-api-key だけ | Postgres 47・URI 4・MongoDB 3 |
| 本物 | 0 | verified 0 |
| 時間 | 2.7 秒 | 12.5 秒（うち接続の試し 31 秒分を並べて） |
| 重なり | 0 件（同じ物を 1 つも拾っていない） | |

- gitleaks の 37 件: 生成物の埋め込み仕様 25（oapi.gen.go・day33 の `*.api.mdx`）、手元の Supabase の既定のキー 5、WebSocket の RFC の例 3、day62 の実験用 DB のパスワード 2、day68 の手元の署名の鍵（EC の秘密鍵）とテストの偽物 2。どれも day30 以降に `.gitleaksignore` に理由つきで入れてあり、設定ありでは 0 件
- trufflehog の 54 件: compose・CI・実験のスクリプトの接続文字列（`postgres://app:...@db:5432/...`）。verify は実際にそのホストへ繋ぎに行き、`db`・`db-replica`・`pg-order` は手元にないので「no such host」で終わる。Cloud Run の day11 は `<プロジェクト>` に置き換えてあった
- 2 つは見る物が違う。gitleaks は `KEY = "..."` のような「名前＋ばらついた値」、trufflehog は形の決まった物（接続文字列・発行元のキー）だけで、day62 の `password=` の値も EC の秘密鍵も拾わない
- `gitleaks git --gitleaks-ignore-path <空のファイル>` は、作業ツリーの `.gitleaksignore` も読む。素の結果を見るには、設定のない clone で流す
- 秘密ではないが、day27・day38 の `node_modules`（178 ファイルずつ）が履歴に残っている（後のコミットで消して gitignore に足した）。履歴で一番大きいのは day88 のスクリーンショット（3.7 MB）

## ステップ2: 秘密以外で、公開すると困る物

ステップ1の道具は鍵の形しか探さないので、作者・手元のパス・クラウドの ID・業務の記述を grep で探した（[step2.sh](lab/step2.sh)）。

| 物 | 履歴で一度でも | 今のファイル | どこに |
|---|---|---|---|
| 個人のメールアドレス | コミット 921 / 1,372（Author・Committer） | 中身には 0 | 手元で作ったコミット全部。noreply は GitHub の画面でマージした物だけ |
| 手元のパス `/Users/<ユーザー名>` | 8 ファイル | 5 ファイル | day87・88 の計測の出力、day59 のスタックトレース。day3・day11 の README は後で消した |
| GCP のプロジェクト ID | 5 ファイル | 0 | day3・day5 の README（README の見直しで消した）、day75 の一時的な workflow |
| プロジェクト番号・run.app の URL | 2 ファイル（URL 17 回） | 0 | day5 の README |
| AWS のアカウント ID | 0 | 0 | |
| 業務の技術構成 | コミット 3・PR の本文 1 | 2 ファイル | day35 の README（仕事の構成）、day18 のコミット・PR（移行中の言語）、day92 が集めた `prs.json` に写り込み |

- 一番多いのはファイルではなくコミットの作者。手元の git の `user.email` が個人のアドレスのままで、1 日目から今日まで全部に付いている。中身を grep しても見つからない
- 消した物は今のファイルを見ても 0 で、履歴にだけ残る（GCP の ID・番号・URL は全部これ）
- 勤務先の名前は 0。`転職`・`上司`・社内規程の言葉は、day65・66 の架空の会社と投稿の種だった
- 業務の記述は git の外（PR の本文）にもあり、day92 で PR を JSON に集めた時にファイルへ写っていた。履歴を書き換えても PR の本文は残る
