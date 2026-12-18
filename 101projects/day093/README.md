# day93 公開の前の検査

private の 101projects を公開する前に、履歴全体に残っている秘密と個人情報・業務の記述を探し、見つけた物の始末（無効化と履歴の書き換え）を比べる。LICENSE・`SECURITY.md` を置き、公開すると使えるようになる設定（Rulesets・secret scanning・CodeQL）を試す。公開そのものはしない。

ステップ: 1=秘密の検査、2=秘密以外の公開で困るもの、3=見つけた物の始末、4=LICENSE と SECURITY.md、5=公開で変わる設定、6=まとめ、7=新しいリポジトリへ移す

## ステータス

完了

## まとめ

| 公開すると読める物 | 見つけた数 | 始末 |
|---|---|---|
| 本物の鍵 | 0（gitleaks 37・trufflehog 54 は全部、手元の既定の値・実験用・生成物） | なし |
| 個人のメール（コミットの作者） | 921 / 1,372 コミット | 決めること。書き換えても PR の ref に残る |
| 手元のパス | 8 ファイル（今 5） | 今のファイルは `~` に置き換えた。履歴の 8 は残す |
| GCP のプロジェクト ID・番号 | 履歴にだけ 5・2 ファイル | 決めること（書き換えないと残る） |
| 業務の技術構成 | ファイル 2・コミット 3・PR の本文 1 | 決めること（ファイルと PR の本文は書き換えなしで直せる） |

- 秘密の道具は 2 つで見る物が違い、重なりは 0。gitleaks は「名前＋ばらついた値」、trufflehog は形の決まった物を拾い、verify は実際に繋ぎに行く。unverified は「繋げなかった」だけで、安全の意味ではない
- 一番多いのは鍵ではなく、コミットの作者のメール。ファイルの中には 0 件で、秘密の道具にも grep にも出ない
- 履歴の書き換えは、その所から後ろを全部作り直す（1,355 / 1,355）。`.gitleaksignore` のコミットごとの指紋は全部外れ、パスの規則（`.gitleaks.toml`）だけが残る
- 書き換えて force push しても、GitHub は PR の元のコミットと、指されていないコミットを持ち続け、URL で開ける。一度 push した物を消せるのは、新しいリポジトリに移す時だけ
- public にすると secret scanning・push protection が既定で有効になり、Rulesets が使える。Ruleset は持ち主にも効く
- [LICENSE](../../LICENSE)（MIT）と [SECURITY.md](../../SECURITY.md) を置いた。SNS の依存は GPL・AGPL 0、LGPL（sharp の libvips）と MPL（flagd が引く hashicorp）だけ

決めたこと: 作者のメールを消すため、履歴を書き換えて新しいリポジトリ（poc-sandbox）に移し、101projects は消す（ステップ7）。これからのコミットは、`git config --global user.email` を noreply にした。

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

## ステップ3: 見つけた物の始末（無効化と履歴の書き換え）

鍵は 0 件なので、無効化する物はない。作り直せない物（メール・手元のパス・GCP の ID と番号）と `node_modules` を、mirror の clone に git filter-repo（`--mailmap`・`--replace-text`・`--path ... --invert-paths`）で消し、前と比べた（[step3.sh](lab/step3.sh)）。本物は書き換えていない。

| | 前 | 後 |
|---|---|---|
| ハッシュが変わったコミット | | 1,355 / 1,355（全部） |
| コミット（全部の ref） | 1,373 | 1,355 |
| ref | 364 | 95（`refs/remotes` の PR の ref 276 が消え、origin の枝は `refs/heads` に） |
| 大きさ | 47 MB | 41 MB |
| 個人のメール・手元のパス・GCP の ID と番号 | 922・8 ファイル・5・2 | 0・0・0・0 |
| gitleaks（今の設定のまま） | 0 件 | 12 件 |
| HEAD のツリー | | 変わる（今のファイルにも手元のパスがあるため） |

- 最初のコミットに個人のメールが付いているので、そこから後ろが鎖で全部変わる。メールのない GitHub のマージのコミットも、親が変わるので変わる
- `.gitleaksignore` の指紋は `コミット:ファイル:規則:行` で、ハッシュが変わると 12 件全部が外れて誤検知が戻る。filter-repo はファイルの中のハッシュを直さない。書き換えるなら、指紋を作り直すか、`.gitleaks.toml` のパスの規則に移す
- ハッシュで指すリンクは README に 2 つ（`blob/<sha>`）で、開けなくなる。タグ付きの URL（154 か所）はタグを付け直せば開ける
- mailmap は `<正しいメール> <コミットのメール>` の形。`<>` を付けないと名前として読まれ、エラーなしでメールが残る（1 回目はこれで 922 件のまま）

| | 書き換えない | 履歴を書き換える | 1 コミットの新しいリポジトリ |
|---|---|---|---|
| 消せる物 | なし（載せてよいと決める） | 履歴の中身・作者 | 全部 |
| 消せない物 | | PR の本文・他の clone | なし |
| 払う物 | | ハッシュ全部、`.gitleaksignore`、ハッシュのリンク、force push | ステップごとのコミットと PR という経緯 |

## ステップ4: LICENSE・SECURITY.md・依存のライセンス

ルートに [LICENSE](../../LICENSE)（MIT）と [SECURITY.md](../../SECURITY.md)（GitHub の非公開の脆弱性の報告へ案内し、わざと弱く作った day の実験は対象外と書く）を置いた。SNS の依存のライセンスを、開発用も含めて全部数えた（[step4.sh](lab/step4.sh)。npm は `package-lock.json` の `license`、Go は go-licenses）。

| | 数 | 許諾型 | コピーレフト | 見分けられない |
|---|---|---|---|---|
| web（npm） | 164 パッケージ | 150（MIT 86・Apache 50・ISC 11 など） | LGPL-3.0 14（sharp の libvips） | 0 |
| api（Go） | 118 パッケージ（自分の 46 を除く） | 114 | MPL-2.0 4（hashicorp の 4 つ） | 0 |
| mcp（Go） | 11 パッケージ（自分の 1 を除く） | 11 | 0 | 0 |

- npm の LGPL の 14 個は、Next.js の画像の最適化が使う sharp の、プラットフォームごとの libvips のバイナリ。optional で、入るのはその機械の 1 個だけ（手元は darwin-arm64）。数え方で 14 にも 1 にもなる
- Go の MPL-2.0 の 4 つは、どれも flagd の provider（day74）が間接に引く物で、`go.mod` では `// indirect`。MPL はファイル単位のコピーレフトで、そのファイルを変えた時だけ公開の義務がかかる
- GPL・AGPL は 0
- go-licenses は LICENSE をモジュール（`go.mod` の場所）より上に探しに行かないので、ルートに MIT を置いても自分のパッケージ 46 個は Unknown のまま。CI で使うなら `--ignore sns-api` で自分を除く

## ステップ5: 公開で変わる設定

private の Free では Rulesets・ブランチ保護の API が 403 なので、偽物だけの使い捨ての public リポジトリ（`mtkhash/d93-lab`）で試し、最後に private に戻した（[step5.sh](lab/step5.sh)。作者は `before@example.com`）。

| 試したこと | 結果 |
|---|---|
| public にした時の secret scanning・push protection | 既定で enabled（validity checks・Dependabot の更新は disabled） |
| Ruleset（PR 必須・force push 禁止・消す禁止、bypass list は空）で、持ち主が main に直接 push | 断られる（`Changes must be made through a pull request`） |
| 同じく force push | 断られる（PR 必須の規則で先に止まる） |
| 作者を filter-repo で書き換えて force push（Ruleset を一時的に disabled に） | 通る。main のコミットは全部新しいハッシュに |
| 書き換える前の PR の元のコミットの URL | 開ける（200、`.patch` に `before@example.com`）。`refs/pull/1/head` が元のハッシュを指したまま、PR の画面も元のコミット |
| 書き換える前のマージのコミット（どの ref からも指されない） | 開ける（200） |
| private に戻した後の Rulesets の API | また 403 |

- Ruleset は既定で持ち主にも効く。書き換えた履歴を入れるには、Ruleset を止めるか bypass list に自分を入れる必要があり、その間は守りがない
- 書き換えて force push しても、GitHub は PR の ref と、指されていないコミットを持ち続け、URL を知っていれば誰でも開ける。書き換えで消せるのは「辿れる履歴」だけで、一度 push した物は GitHub の上に残る。101projects の PR（約 300）も同じで、公開の前に書き換えても、公開すれば PR の元のコミットから元の作者が読める
- push protection は day30 で確かめた（`ghp_` で検査値の合う物を GH013 で断る）。今回は試していない

## ステップ6: まとめと後片付け

今のファイルにある手元のパス（day59・87・88 の出力、5 ファイル・35 行）を `~` に置き換えた。手元の mirror の clone は消した。`mtkhash/d93-lab` は private に戻し、消すのは手で行う（gh のトークンに `delete_repo` がない）。trufflehog と git-filter-repo は Homebrew で入れたまま残す。

## ステップ7: 新しいリポジトリへ移す

書き換えても PR の ref に元のメールが残る（ステップ5）ので、書き換えた履歴を新しい private のリポジトリ `mtkhash/poc-sandbox` に push した（[migrate.sh](lab/migrate.sh)）。持っていったのは main とタグだけで、PR は持っていけない。

| 確かめたこと | 結果 |
|---|---|
| コミット・タグ | 1,272（＋ `.gitleaksignore` の付け替え 1）・38 |
| 作者のメール | noreply 1,148・Dependabot 121・Claude 4。個人のアドレス 0 |
| 作者の日時 | 最初と最後が元と同じ（草は元の日付で数える） |
| 手元のパス・GCP の ID と番号・メッセージの `#N` | 0・0・0（`#N` は新しいリポジトリの別の Issue につながるので `PR N` に） |
| GitHub の PR の ref | 0 |
| `.gitleaksignore` | filter-repo の commit-map で 12 件の指紋を付け替え、gitleaks 0 件 |

- URL の置き換え（`github.com/mtkhash/101projects` → `poc-sandbox`、198 か所）は、day70・71 の Go のモジュールの名前も変える。`*.pb.go` は proto の定義を長さ付きのバイト列で埋め込んでいて、長さの違う名前（`sandbox`）にすると起動時に panic した（`slice bounds out of range`）。`poc-sandbox` は `101projects` と同じ 11 文字で、ビルドもテストも通った
- 移した後、`101projects/` の階層にまとめた（`git mv`）。GitHub・git・Claude Code が root で読む物（`.github/`・`.githooks/`・`.claude/`・`.gitleaks*`・LICENSE・SECURITY.md・AGENTS.md）は root に残した
- 直したのは workflow の 56 か所・dependabot の 16 か所・`.gitleaks.toml` の 2 つ（`^(101projects/)?` で古いコミットのパスにも当てる）・root を指す相対リンク 9 個・スクリプト 1 つ。`.gitleaksignore` とタグ付きの URL は、古いコミットのパスを指すので直さない
- Markdown の相対リンクは 981 のうち壊れたのが 13 で、移す前と同じ（[linkcheck.py](lab/linkcheck.py)）。actionlint の指摘・`gitleaks dir` の結果も、移す前と同じ

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 履歴全体に本物の秘密が残っていないか | 0。gitleaks 37・trufflehog 54（verified 0）は全部、理由つきで除いた物か接続文字列（1） |
| 2 つの道具で何が違うか | 重なり 0。見る物の形が違う（1） |
| 秘密以外で公開すると困る物は何か | 作者のメール 921 コミット、手元のパス 8 ファイル、GCP の ID・番号（履歴だけ）、業務の構成の記述（2） |
| 無効化と履歴の書き換えで、何を払うか | 鍵は 0 で無効化は不要。書き換えはハッシュ全部・`.gitleaksignore`・ハッシュのリンク（3） |
| 書き換えで消せるか | 辿れる履歴からは消える。PR の ref と指されないコミットは GitHub に残り、URL で開ける（5） |
| LICENSE と依存のライセンス | MIT。依存は GPL・AGPL 0、LGPL 14（実際に入るのは 1）・MPL 4（4） |
| 公開で変わる設定 | secret scanning・push protection が既定で有効、Rulesets が持ち主にも効く（5） |
