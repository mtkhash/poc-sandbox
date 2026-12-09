# day76: 守りの残り（gitleaks を push の前に・依存の棚卸し・distroless と cosign・BFF からだと証明する）

アイデアメモの「セキュリティ・依存関係の管理」と、SNS の改善案の「イメージの残り」「BFF からの呼び出しだと証明する」。コードは [products/sns/](../products/sns/README.md) を直す。

1=gitleaks を push の前に、2=依存の棚卸し、3=distroless、4=cosign の署名、5=BFF からだと証明する、6=まとめと片付け

## ステータス

完了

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

## ステップ2: 依存の棚卸し

脆弱性の検査（day7・day30）は、穴が見つかった依存しか知らせない。直の依存ごとに**最新の版が出た日**を並べ、2年以上前（2024-12-09 より前）を「止まった」とした。Go は `go list -m -json <モジュール>@latest` の `Time`、npm は `npm view <名前> version time`。

| | 直の依存 | 止まった | 中身 |
|---|---|---|---|
| Go（api＋mcp） | 29 | **1**（3%） | `google/uuid` v1.6.0（2024-01-23。最後のコミット 2024-11、Issue 74） |
| npm（web） | 24（dev 6 を含む） | **2**（8%） | `qrcode` 1.5.4（2024-08-05。最後のコミット同じ日、Issue 128）、`server-only` 0.0.1（2022-09。中身のない印の包みで、変える所がない） |
| 参考: day4 の Go | 1 | 1 | `skip2/go-qrcode`（最後のコミット 2020-06） |

- 残りは全部この3か月の版。古いのは、版を上げ忘れた物（OTel・`next` 16.4.6 → 16.5.1 など）で、止まった物ではない
- `google/uuid` は、**Go 1.27 の標準ライブラリの `uuid`**（`New`・`NewV7`・`Parse`・`MustParse`・`Nil()`）で置き換えられる。SNS は 61 ファイルで使い、`uuid.UUID` が 566 か所。標準にないのは `NewSHA1`（v5。1か所）・`Must`・`NewString` と、`Nil` が関数になる所だけ。pgx での読み書きは試していない（置き換えはしない）
- `qrcode`（npm）は `src/app/actions.ts` の2段階認証の QR の1か所だけ。止まっていても入力は自分の作る `otpauth://` の文字列なので、穴が見つかった時に替える候補として残す

**GHCR**: 置いてあるのは day4 の `qr-api`（private）だけで、版は **48**（タグ付き 10、タグなし 38）。タグなしは、1回の push ごとに付いてくる各 CPU のマニフェストと BuildKit の添付（約4つずつ）。保持のルールがないので、main に push するたびに約5つ増える。ステップ6で、新しい3回分とその子だけを残すジョブを CI に足した。

**手元の認証情報**:

| どこ | 何が入っていたか | 扱い |
|---|---|---|
| gh（キーチェーン） | スコープ `repo`・`workflow`・`read:packages`・`gist`・`read:org` | `repo` は全部の private リポジトリへの書き込み。`read:packages` は day4 の `docker login ghcr.io` 用 |
| docker（`credsStore: desktop`） | ECR の1件だけ（期限 12 時間のトークンで、もう切れている）。Artifact Registry は `gcloud` の helper | ghcr.io のログインは残っていなかった |
| gcloud・aws | 一覧のコマンドが自動の許可の判定で断られ、見ていない | |

| 問い | 選んだ予想 | Claude の予想 | 結果 |
|---|---|---|---|
| 止まった依存の割合が高いのは | npm | Go | **npm**（8% と 3%） |
| 直の依存のうち止まった数（問いでは 47 と書いたが、dev を足すと 53） | 4つ以上 | 1〜3 | **3**（Go 1・npm 2） |

止まった3つのうち1つ（`server-only`）は、完成していて変える所がないだけの物だった。日付だけでは「放置」と「完成」を分けられず、最後のコミット・Issue の数・代わり（標準ライブラリ）があるかを並べて決める。

## ステップ3: distroless

web（Next.js）の実行の段を、`node:24-alpine`（npm・yarn を `rm`。day30）から `gcr.io/distroless/nodejs24-debian13:nonroot` に変えた（[web/Dockerfile](https://github.com/mtkhash/poc-sandbox/blob/day76/products/sns/web/Dockerfile)）。`CMD ["server.js"]` だけで、compose の中でもそのまま動いた（シェルを使うヘルスチェックはなかった）。

| | 大きさ | 中身 | Trivy（全部） | HIGH | 直す版がない |
|---|---|---|---|---|---|
| alpine＋`rm`（手元にあった 11-11 のベース） | 210 MB | ベースの層に npm 18.8 MB・yarn 5.1 MB が残る。`sh` がある | 28 | **7**（busybox・OpenSSL） | 0 |
| alpine＋`rm`（`--pull` で取り直し） | 211 MB | 同じ | **0** | 0 | 0 |
| distroless | **205 MB** | node 124 MB＋Debian の部品 約 12 MB。`sh` がない（`exec: "sh": executable file not found`） | **48** | 0 | **40**（affected 38・fix_deferred 2） |

- 大きさはほぼ同じ。npm・yarn の 24 MB が減った分を、glibc・libstdc++ などの Debian の部品が埋めた
- distroless の 48 件は libc6・libstdc++6・gcc-14-base などの LOW・MEDIUM で、ほとんどは Debian が「直さない・後で」とした物。直せる 8 件（libc6 の deb13u6）は、distroless がまだ作り直していないだけ
- alpine の HIGH 7 件は、**手元のベースが古かった**だけ。`--pull` で 0 になった。CI は毎回取り直すので起きないが、手元のキャッシュから作ったイメージは古いベースのまま出る
- CI の Trivy は `HIGH,CRITICAL`・`ignore-unfixed` なので、distroless でも止まらない

| 問い | 選んだ予想 | Claude の予想 | 結果 |
|---|---|---|---|
| 大きさ | distroless が小さい | 同じくらい（±10%） | **同じくらい**（205 MB と 210 MB。-2%） |
| Trivy の数 | distroless が少ない | distroless が多い | **distroless が多い**（48 と、取り直した alpine の 0） |

distroless で得たのは、件数でも大きさでもなく、**シェルと npm がイメージのどこにもない**こと（乗っ取られた時に使える道具と、検査の対象が減る）。払うのは、`docker exec sh` で調べられないことと、Trivy の LOW・MEDIUM の「直さない」の件数（数だけ見ると alpine より悪く見える）。

## ステップ4: cosign の署名

cosign 3.1.6。手元の `registry:2`（`127.0.0.1:5076`）に api のイメージを置き、`cosign generate-key-pair` の鍵 a・b で試した（鍵はリポジトリの外。外には push していない）。

**公開の台帳（Rekor）**: 鍵ありでも、`cosign sign --key` の既定は公開の Sigstore の Rekor に記録する。端末では利用規約と「消せない公開の記録になる」という説明を出し、`[y/N]` で確かめる（答えがないので断られ、何も出なかった）。`--yes` を付けると聞かずに載せる。v3 では `--tlog-upload=false` が使えず、台帳のない設定（`cosign signing-config create --out offline.json`。中身は `rekorTlogConfig:{}`）を `--signing-config` で渡した。署名はレジストリに `sha256-<ダイジェスト>` のタグの物として置かれた。

| # | 確かめ方 | 結果 |
|---|---|---|
| 1 | 鍵 a・`:latest`・既定 | 落ちる: `not enough verified log entries from transparency log: 0 < 1`（台帳にない署名は、既定では受け付けない） |
| 2 | 鍵 a・`--insecure-ignore-tlog=true` | 通る（WARNING 付き） |
| 3 | 別の鍵 b | 落ちる: `accepted signatures do not match threshold, Found: 0, Expected 1` |
| 4 | 別のイメージ（web）を同じ `:latest` で push した後 | 落ちる: `no signatures found`（`:latest` は `sha256:d5bb…` から `sha256:ef90…` に変わった） |
| 5 | 4 の後で、前のダイジェスト（`@sha256:d5bb…`）を名指し | 通る |

- 署名はダイジェストに付くので、タグの付け替えは見抜ける（4）。ただし `docker pull :latest` は何も言わずに付け替えた方（web の `server.js`）を落とした。確かめる側が `verify` しなければ止まらず、確かめた後もタグで動かすと、その間に付け替えられる。**確かめたダイジェストで動かす**
- 台帳を使わない鍵ありの署名は、確かめる側も「台帳を見ない」と明示しないと通らない（1・2）。private の物は公開の台帳に載せたくないので、鍵ありで台帳なしにすると、`--insecure-` の付いた設定を両側で持つことになる

| 問い | 選んだ予想 | Claude の予想 | 結果 |
|---|---|---|---|
| `:latest` を付け替えた後の verify | 通る | 落ちる | **落ちる**（`no signatures found`） |
| 何も付けずに sign すると、公開の台帳に出るか | 出ない | 確かめてから出す | **確かめてから出す**（端末で `[y/N]`。`--yes` なら黙って出す） |

鍵ありの署名で得たのは「この鍵の持ち主が、このダイジェストを出した」ことの証明で、払うのは鍵の保管と、確かめる側の手間（台帳の設定・ダイジェストで動かす）。day30 の provenance（自己申告）と違い、鍵がなければ書けない。ただし、鍵が CI の秘密に置かれていれば、CI を乗っ取った人は正しく署名できる（鍵なしの署名は、証明書にワークフローとコミットが入るので、どこで作ったかまで縛れる）。

## ステップ5: BFF からの呼び出しだと証明する（サービス用のトークンと mTLS）

Go は利用者の JWT さえあれば、誰が直に呼んでも答えていた。内部の口（`/` の鎖）だけに `requireBFF`（[bffauth.go](https://github.com/mtkhash/poc-sandbox/blob/day76/products/sns/api/bffauth.go)）を足し、`BFF_AUTH` で切り替える（既定の空は今と同じ）。`/v1`・`/v2`（MCP もここ）・OAuth の窓口・`/readyz` は別の口なので対象外、`POST /backchannel-logout`（IdP が直に送る）だけ除いた。

- **token**: BFF が毎回、HS256 の JWT（`sub=sns-web`・`aud=sns-api`・寿命 60 秒以内）を作って `X-Service-Token` に付ける。web は依存なしで `node:crypto` の HMAC（[go-fetch.ts](https://github.com/mtkhash/poc-sandbox/blob/day76/products/sns/web/src/lib/api/go-fetch.ts)）
- **mtls**: Go が `:8443` で `RequireAndVerifyClientCert`。内部の口は検証済みの証明書の名前が `sns-web` の時だけ通し、平文の `:8080` は 401。証明書は [step5-certs.sh](step5-certs.sh)（手元の CA。出力の `certs/` は gitignore）。web は undici の Agent を使う（依存に `undici` を足した）
- Go を呼ぶ6か所（goClient・401 の呼び直し・proxy・events・summary・lab）を `goFetch` にまとめた

**mtls の最初の失敗**: BFF の操作が全部 `fetch failed`（`UNABLE_TO_VERIFY_LEAF_SIGNATURE`）。Next.js が書き換えた fetch は `dispatcher` の欄を落としていた（Next.js の外の Node では効く）。mtls の時だけ undici の `fetch` を直に使って通した。払うのは、Next.js と @vercel/otel の fetch のスパンを通らないこと（traceparent は自分で付ける）。

**BFF を通す操作**（[step5-flow.mjs](step5-flow.mjs)。登録 → タイムライン → 投稿 → 読み直し → 別のブラウザでログイン）は、なし・token・mtls（直した後）の全部で 200。

**ホストから Go に直に、有効な利用者の JWT を付けて `GET /me`**（[step5-direct.sh](step5-direct.sh)）:

| モード | 呼び方 | 結果 |
|---|---|---|
| なし | 8101・JWT だけ | **200**（今まで） |
| token | JWT だけ | 401（`X-Service-Token がない`） |
| token | 期限切れ・aud 違い・寿命 1 時間 | 401（`token is expired`・`invalid audience`・`寿命が 1m0s を超える`） |
| token | 正しいトークン | 200 |
| mtls | 8101（平文） | 401（`TLS でない（平文の口）`） |
| mtls | 8443・証明書なし | 握手で切れる（Go: `tls: client didn't provide a certificate`） |
| mtls | 8443・別の CA の `CN=sns-web` | 握手で切れる（curl: `tlsv1 alert unknown ca`） |
| mtls | 8443・同じ CA の `CN=lb` | 401（`証明書の名前が "lb"`） |
| mtls | 8443・正しい証明書 | 200 |

mTLS は、証明書がなければ **HTTP に届く前**に切れる。同じ CA が出した別の名前の証明書は握手を通るので、名前の確認は自分で書く。

**間に lb（day74 の nginx）を挟んだ時**:

| 構成 | BFF の操作 | Go が見たもの |
|---|---|---|
| token、`http://lb:8080`（lb の設定は変えない） | **通る** | ヘッダーがそのまま届く（2台に 8・7 回、拒否 0） |
| mtls、`https://lb:8443` を nginx の平文の口へ | 失敗 | BFF: `ERR_SSL_WRONG_VERSION_NUMBER`、nginx は ClientHello に 400 |
| mtls、全部平文 | 失敗 | `TLS でない（平文の口）` |
| (a) nginx の `stream` で TCP を流す（[mtls-stream.conf](https://github.com/mtkhash/poc-sandbox/blob/day76/products/sns/lb/mtls-stream.conf)） | 通る | BFF の証明書。ただし振り分けは**接続ごと**（2本が1本ずつ） |
| (b) nginx で TLS を終わらせ、自分の `CN=lb` で張り直す（[mtls-reencrypt.conf](https://github.com/mtkhash/poc-sandbox/blob/day76/products/sns/lb/mtls-reencrypt.conf)） | 失敗 | nginx は BFF を確かめた（`verify=SUCCESS`）が、Go は `証明書の名前が "lb"` で 401 |
| (b) で nginx に `CN=sns-web` を持たせる | 通る | Go が見るのは nginx が出した証明書（BFF のものではない） |

測る途中で、`up --build api` では api2 のイメージが作り直されず、半分の要求が守りのない古いコードに行っていた（作り直して測り直した）。

**遅れ**（compose のネットワークの中から、順に 2000 回。2回の値）:

| モード | DB を引かない口 平均 ms | `/me`（DB を引く）平均 ms | `/me` p99 |
|---|---|---|---|
| なし | 0.111 / 0.103 | 0.325 / 0.322 | 0.758 / 0.576 |
| token（毎回署名） | 0.127 / 0.126 | 0.333 / 0.337 | 0.476 / 0.599 |
| mtls（keep-alive） | 0.118 / 0.106 | 0.321 / 0.321 | 0.553 / 0.445 |
| mtls（毎回接続し直す） | **1.298** / 1.298 | **1.532** / 1.542 | 2.248 / 2.244 |

トークン1つの作成は Node で 1.9 µs、Go での検証は 3.3 µs（47 allocs）。

| 問い | 選んだ予想 | Claude の予想 | 結果 |
|---|---|---|---|
| lb を挟んだ時、設定を変えずに Go まで届く証明 | どちらも届かない | トークンだけ | **トークンだけ** |
| keep-alive の時の1回あたりの遅れ | 同じくらい | 同じくらい | **同じくらい**（どちらも +0.01〜0.02 ms で、DB を引く口では誤差。接続し直す mTLS だけ +1.2 ms） |

トークンは HTTP の中身なので中継を越え、どこに何台挟んでも届く。代わりに、漏れれば期限（60 秒）まで誰でも使え、鍵（`SERVICE_TOKEN_KEY`）を BFF と Go の両方に配る。mTLS は「証明書を持つ接続」しか HTTP まで届かない強さの代わりに、**中継を挟むと、Go が確かめるのは隣の接続の相手**になり、中継ごとに証明書を持たせるか、TCP のまま流して L7 の振り分けをあきらめる。遅れは keep-alive さえ効けばどちらも問題にならず、効かない（毎回接続する）と mTLS は約 12 倍になる。

## ステップ6: まとめ

**GHCR の保持のルール**: [qr-api-go.yml](https://github.com/mtkhash/poc-sandbox/blob/day76/.github/workflows/qr-api-go.yml) に `prune` のジョブを足した。タグ付きを新しい順に3つ残し、それが指す子（各 CPU のマニフェストと添付）を**マニフェストから**集めて残す（タグなしを日付で選んで消すと、残したイメージが壊れる）。PR では一覧を出すだけで、main への push で消す。手元で同じ選び方を読むだけで流すと、1回の push は5つ（索引・amd64・arm64・添付2つ）で、全部 48・残す 15・消す 33（タグ付き 7 を含む）。残す子は全部が GHCR の版の一覧にあった。GITHUB_TOKEN で消せるか（パッケージの設定で、このリポジトリに Admin の権限が要る）は、マージの後の最初の push で分かる。

`BFF_AUTH` の既定は空のまま（実験用の口）。前の day の道具は 8101 の内部の口を直に呼ぶので、既定にすると止まる。

### 実測で書き直したトレードオフ

| 題材 | 得るもの | 払うもの（実測） |
|---|---|---|
| git のフック（pre-commit・pre-push） | 人も Claude も止める。pre-push が `--no-verify`・`cherry-pick` の分を拾う（A〜H の 5） | clone ごとに `core.hooksPath` を打つ。自分で飛ばす人（`push --no-verify`・`-c core.hooksPath`）は止まらない。待ちは 0.04 秒 |
| Claude Code のフック | 書く前に止める。フックのない clone でも Claude は止める（3） | 人は見えない。文字列の判定で、誤検知（メッセージ・heredoc・このまとめを書くスクリプトの中の `--no-verify`）と見逃し（1行の `add && commit`、スクリプト、`cd` の読み違い）の両方が出た |
| 依存の棚卸し | 脆弱性の検査に出ない「止まった依存」が見える（53 のうち 3） | 日付だけでは「完成」と「放置」を分けられない（`server-only`）。最後のコミット・Issue・代わりを見る手間 |
| distroless | シェルと npm がイメージのどこにもない | 大きさは同じ（205 と 210 MB）。Trivy は Debian の直さない LOW・MEDIUM で 48 件（取り直した alpine は 0）。`exec sh` で調べられない |
| cosign（鍵あり） | 付け替えた `:latest` を `no signatures found` で落とす | 既定は公開の台帳に載せる（`--yes` で黙って）。台帳なしは確かめる側も `--insecure-ignore-tlog`。`docker pull :latest` は確かめない |
| サービス用のトークン | 設定を変えずに lb を越える。直の呼び出しは 401 | 鍵を BFF と Go に配る。漏れたら 60 秒は使える。+0.01〜0.02 ms |
| mTLS | 証明書がなければ HTTP に届かない（握手で切れる） | 中継で途切れる（TCP のまま流すと接続ごとの振り分け、張り直すと Go が見るのは中継の証明書）。Next.js の fetch が `dispatcher` を落とす。毎回接続し直すと +1.2 ms |

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| gitleaks を手元のどこで動かせば、どの抜け道を塞げるか | git のフックが 5、Claude のフックが 3。合わせても `push --no-verify` と新しい clone の人は残る（1） |
| 更新の止まった依存はどれだけあるか | 直の依存 53 のうち 3（`google/uuid` は Go 1.27 の標準で置き換えられる）。GHCR に 48 版、gh のトークンは `repo`（2） |
| distroless で何が減るか | 大きさは減らず、シェルと npm が消える。Trivy の数はむしろ増える（3） |
| 署名でタグの付け替えに気づけるか | 気づける。ただし確かめる側がダイジェストで動かす時だけ（4） |
| BFF からだと Go に証明させられるか | token・mTLS とも、BFF の操作は通り、直の呼び出しは止まる。中継を越えるのは token（5） |

## 後片付け

手元のレジストリ（`day76-registry`）と `registry:2`、`day76-web:*` のイメージ、cosign の鍵 a・b、使い捨てのリポジトリ、`day076/certs/`（[step5-certs.sh](step5-certs.sh) で作り直せる）を消した。compose は既定（`BFF_AUTH` なし・lb なし）に戻した。残したのは、`.githooks/`・`.claude/hooks/`（このリポジトリで使い続ける）、cosign（Homebrew）、web の distroless、`BFF_AUTH` の口と lb の実験用の設定、`prune` のジョブ。
