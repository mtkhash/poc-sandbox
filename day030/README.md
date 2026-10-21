# day30: GitHub のセキュリティ機能・SBOM

アイデアメモの「セキュリティ・依存関係の管理（day7 の続き）」。secret scanning・CodeQL・イメージへの SBOM と provenance の添付を、SNS（[products/sns/](../products/sns/README.md)）の Go と Next.js のイメージを題材に試す。

## ステータス

完了（2026-10-21）

## 位置づけ

- このリポジトリは private（個人のアカウント）なので、GitHub の secret scanning・CodeQL（code scanning）・artifact attestations は使えない（ステップ1）。無料の道具で同じ役割をこのリポジトリで行い、GitHub の本物は使い捨ての public リポジトリ（中身は [lab/](lab/)。わざと危ないコードだけ）で試して比べた
- イメージの置き場所は手元の `registry:2`（`127.0.0.1:5030`）。外には push していない
- コードは [products/sns/](../products/sns/README.md) を直接直す（day29 の終わりはタグ `day29`）

## 進め方

1=使える機能の確認、2=秘密（gitleaks と push protection）、3=SBOM と provenance、4=コードの静的解析（Semgrep と CodeQL）、5=CI に入れる、6=まとめ

## ステップ1: private で使えるもの

| 機能 | public | private（個人の Free/Pro） |
|---|---|---|
| secret scanning・push protection | 無料。新しいリポジトリで最初から有効 | 使えない（Team/Enterprise の組織で Secret Protection を買う） |
| CodeQL（code scanning） | 無料 | 使えない（Code Security）。CodeQL CLI も、OSS でないコードの CI での利用は有料 |
| artifact attestations（`attest-build-provenance`） | 無料（公開の Sigstore・透明性ログ） | 使えない（Enterprise Cloud） |
| 依存グラフ・Dependabot アラート・SBOM の書き出し | 無料 | 無料。`gh api repos/<所有者>/<名前>/dependency-graph/sbom` で SPDX 2.3、2,243 件 |
| BuildKit の SBOM・provenance | GitHub に関係なく無料（イメージと同じレジストリに置く） | |

API で確かめると、`secret-scanning/alerts` は 404「disabled」、`code-scanning/alerts` は 403「not enabled」だった。

## ステップ2: 秘密（gitleaks と push protection）

**gitleaks**（8.30.1）で、このリポジトリの全部の履歴（358 コミット、24 MB）を 1.2 秒で調べ、6 件。どれも秘密ではなかった:

| 件数 | 中身 | 扱い |
|---|---|---|
| 5 | 手元の Supabase の既定のキー（day21・day24。どの手元の環境でも同じ値） | 指紋を [.gitleaksignore](https://github.com/mtkhash/poc-sandbox/blob/day30/.gitleaksignore) へ |
| 1 | oapi-codegen が Go に埋め込んだ仕様（gzip ＋ base64） | 仕様を変えるたびに作り直されるので、[.gitleaks.toml](https://github.com/mtkhash/poc-sandbox/blob/day30/.gitleaks.toml) でこのファイルの `generic-api-key` だけを除く |

本物のキー（`products/sns/.env` の Anthropic・Google）は gitignore されていて、履歴にもなかった。作業ツリーを調べる `gitleaks dir` は、その `.env` も見つける（9 件）。

**push protection**（使い捨ての public リポジトリ）: [lab/fake-tokens.py](lab/fake-tokens.py) で作った形だけの偽物 5 つを push した。

| 偽物 | GitHub | gitleaks |
|---|---|---|
| `ghp_`（末尾 6 文字の CRC32 の検査値が正しい） | **止めた**（GH013） | 見つけた |
| `ghp_`（検査値が合わない） | 通した | 見つけた |
| `sk-ant-api03-…`（Anthropic の形） | 通した | 見つけた |
| AWS のキー ID・秘密鍵 | **2 つとも止めた** | 見つけた |

GitHub は push を受け取る前に断るので、偽物は外に出ていない。止めた理由ごとに「許可する URL」が出る（理由を選んで通せる）。GitHub は形の決まった規則と検査値で誤検知を少なくし、gitleaks は広く拾う代わりに、上の 6 件のような誤検知を自分で除く。

## ステップ3: SBOM と provenance

`docker buildx build --sbom=true --provenance=mode=max --push`。docker の既定のドライバーでは添付を保存できないので、`docker-container` のビルダー（`--driver-opt network=host`）で作った。添付はイメージと同じ索引に、`platform: unknown/unknown` の `attestation-manifest` として入る。中身は `docker buildx imagetools inspect <イメージ> --format '{{json .SBOM}}'`（`.Provenance`）。

**SBOM**（syft 1.51.0 が BuildKit の中で作る。SPDX 2.3）:

| | 宣言の数 | SBOM | 中身 |
|---|---|---|---|
| api（scratch） | `go list -m all` 239・go.sum 137 | **59** | バイナリに入ったモジュール 58 ＋ `stdlib go1.27.3`。テストや道具だけの依存は入らない |
| web（`node:24-alpine`） | package-lock 120（dev 以外 96） | **255**（npm 234・apk 19・node） | npm 234 のうち **145 はベースイメージの npm CLI・yarn**（day7 と同じ）、**54 は Next.js が `next/dist` に同梱した依存**（lock に載らない） |

- イメージの中を調べるので、lock にない同梱の依存も、ベースイメージの物も出る。代わりに `sns-api` 自身の版は `UNKNOWN`（ビルドの文脈に `.git` がない）
- **Trivy に SBOM を渡すと、OS のパッケージを調べなかった**: イメージを直接調べると 13 件、SBOM からだと 12 件で、apk の zlib（MEDIUM）が抜けた。purl には `distro=alpine-3.24.2` があるが、Trivy は SPDX から OS を判定できず（`Family: none`）、apk の 19 件を何も言わずに飛ばした。作る道具と読む道具の組み合わせで抜けが出るので、CI ではイメージを直接調べる

**provenance**（SLSA v1 の形）に入っていたもの: Dockerfile の全文（base64）、ベースイメージのダイジェスト（`golang:1.27-alpine@sha256:f2c8…`）、各段の LLB、ビルドの時刻、`vcs.revision`（e35af39）と `vcs.source`。`builder.id` は空で、署名はない。

| 試したこと | 結果 |
|---|---|
| `--build-arg NPM_TOKEN=…` | `mode=max` の provenance に 3 か所残った。`mode=min` には残らないが、**どちらの mode でも `docker history` に残る** |
| `--secret id=gh,…`（`RUN --mount=type=secret`） | 値はどこにも残らず、provenance には id だけ |
| ファイルを書き換えた（コミットしていない）作業ツリーからビルド | provenance は同じ `e35af39` のまま。変えたことは記録されない |

BuildKit の provenance は「ビルドした人が自分で書いた申告」で、手元で作れば何でも書ける。

**GitHub の artifact attestations**（public リポジトリで、`actions/attest-build-provenance` v4.2.2）と比べた。CI で Go のバイナリをビルドして添付し、落として `gh attestation verify lab -R mtkhash/day30-security-lab` で確かめた:

- 通った。署名の証明書（Sigstore。GitHub Actions の OIDC トークンと引き換えに出る、短い期限の証明書）に、リポジトリ・コミット（af20a23）・ワークフローのファイル（`attest.yml@refs/heads/main`）・実行の URL・`runnerEnvironment: github-hosted` が入っていた。公開の透明性ログ（Rekor）にも載る
- 1 バイト足したファイルは 404（そのダイジェストの添付がない）。同じファイルを別のリポジトリ（`-R mtkhash/101projects`）として確かめても 404
- private で Enterprise Cloud なら、透明性ログのない GitHub の Sigstore を使う。public の Rekor には、リポジトリ名・ワークフロー名が誰でも読める形で残るため

| | BuildKit の provenance | GitHub の attestations |
|---|---|---|
| 誰が書くか | ビルドした人（手元でも CI でも） | GitHub のランナーで、ワークフローの身元で署名 |
| 偽れるか | 書き換えた作業ツリーでも同じコミットになる・自分で書ける | 署名は OIDC の身元にひも付き、中身を変えると確かめが失敗する |
| private の個人 | 使える | 使えない |

## ステップ4: コードの静的解析（Semgrep と CodeQL）

**Semgrep**（1.181.0、`p/golang`・`p/typescript`・`p/react`・`p/nextjs`・`p/secrets`。生成したコードは除く）で SNS の 75 ファイルを 4 秒、2 件:

- `use-tls`（`http.ListenAndServe`）: TLS は手前で終える前提なので、規則ごと除いた
- **`gcm-no-tag-length`**（[web/src/lib/seal.ts](https://github.com/mtkhash/poc-sandbox/blob/day30/products/sns/web/src/lib/seal.ts)）: `createDecipheriv` に `authTagLength` がない。イメージの Node 24 で確かめると、**4 バイトに切った認証タグでも復号が通った**（手元の Node 26 は既定で断る）。SNS の `decrypt` はタグを 12〜28 バイト目から切るので、短くなるのは 28 バイト未満の値の時だけで、その時は本体が空で `JSON.parse` が失敗する。悪用はできないが、`{ authTagLength: 16 }` を足して直した

**CodeQL と比べた**（public リポジトリに、わざと危ない書き方を 6 つ置いた。[lab/](lab/)。CodeQL は `security-extended`）:

| 書き方 | CodeQL | Semgrep |
|---|---|---|
| Go: 入力を文字列でつないだ SQL | 見つけた（high） | 見つけた |
| Go: 入力をそのまま HTML へ（`fmt.Fprintf`） | 見つけた（high） | 見つけた |
| Go: 入力をシェルへ（`exec.Command("sh", "-c", …)`） | **見つけた（critical）** | 見逃した |
| TS: GCM の `authTagLength` なし | 見逃した | **見つけた** |
| TS: 引数の URL から `innerHTML`・`new RegExp` | 見逃した | 見逃した |
| TS: `location.href` から `innerHTML`・`new RegExp` | `innerHTML` を見つけた（high）、`RegExp` は見逃した | `innerHTML` を見つけた、`RegExp` は見逃した |

- CodeQL は、入力の出どころ（HTTP のリクエスト・`location`）から危ない使い道まで、値の流れを追う。引数で受け取るだけの関数は、出どころが見えないので見つけない。Semgrep の無料の規則は、主に 1 つの式・関数の形を見る（値の流れを追う規則もあるが、関数をまたがない）
- CodeQL は Go で `build-mode: none` を使えず（`Go does not support the none build mode`）、`autobuild` にした

## ステップ5: CI に入れる

**SNS には day25 から CI がなく、Dependabot の対象にも入っていなかった**。[.github/workflows/sns-security.yml](https://github.com/mtkhash/poc-sandbox/blob/day30/.github/workflows/sns-security.yml) を作り、`products/sns/**` が変わった時に動かす:

| ジョブ | 中身 | 時間 |
|---|---|---|
| `secrets` | gitleaks（版とチェックサムで固定したバイナリ）で全部の履歴（`fetch-depth: 0`） | 7 秒 |
| `sast` | Semgrep（`--error`） | 26 秒 |
| `govulncheck` | Go 1.27 の最新で | 59 秒 |
| `image`（api・web） | `services` の `registry:2` へ SBOM と provenance を付けて push → 成果物に保存 → Trivy でイメージを調べる（修正版のある HIGH 以上で失敗） | 2 分 16 秒・1 分 32 秒 |

- **govulncheck を手元の Go 1.27.1 で動かすと、標準ライブラリの 13 件が出た**。イメージは `golang:1.27-alpine`（1.27.3）でビルドされ、1.27.3 で動かすと呼ばれる脆弱性は 0 件。`setup-go` に `go-version-file` を使うと go.mod の `go 1.27.1`（最低の版）が入るので、`go-version: "1.27"`・`check-latest: true` にした。残る 1 件（`x/crypto/openpgp` は保守されていない）は呼ばれておらず、修正版もない
- **web のイメージから npm・yarn・corepack を消した**（[web/Dockerfile](https://github.com/mtkhash/poc-sandbox/blob/day30/products/sns/web/Dockerfile)）: Trivy の HIGH 4 件は全部ベースイメージの npm CLI の中（brace-expansion・undici など。3 件は修正版あり）で、そのままでは CI が落ちた。消すと SBOM の npm は 234 → 88 件、Trivy は MEDIUM の zlib 1 件だけ。下の層には残る（イメージは小さくならない）が、コンテナの中からは見えない。起動して `/login` が 200 を返すことを確かめた
- [.github/dependabot.yml](https://github.com/mtkhash/poc-sandbox/blob/day30/.github/dependabot.yml) に、SNS の gomod・npm・docker（api・web）・docker-compose を足した
- zizmor の指摘は 0 件

## ステップ6: まとめ

| 役割 | GitHub（private では有料） | このリポジトリで使ったもの | 違い |
|---|---|---|---|
| 秘密 | secret scanning・push protection | gitleaks（CI で全部の履歴） | GitHub は push の前に止め、誤検知が少ない。gitleaks は push の後に CI で見つけるだけで、広く拾い、誤検知を自分で除く |
| コード | CodeQL | Semgrep | CodeQL は値の流れを追い、コマンドインジェクションを見つけた。Semgrep は形を見て、GCM を見つけた。どちらも見逃したものがある |
| 来歴 | artifact attestations（署名） | BuildKit の provenance（署名なし） | 自分で書いた申告か、第三者（GitHub）の署名か |
| 中身 | 依存グラフの SBOM | BuildKit の SBOM（syft） | リポジトリのマニフェストか、イメージに実際に入ったものか |

**ここまでの流れ**: day7 で「範囲の違う道具を重ねる」としたことが、SBOM でも同じだった。SBOM は「中に何があるか」の一覧で、宣言（lock・go.mod）よりも実際の中身に近いが、作る道具と読む道具の組み合わせで黙って抜けが出る（Trivy の apk）。provenance は、署名と、ビルドした場所の身元がないと、ただの申告になる。秘密は、push の前に止める仕組み（push protection）が、後から見つける仕組み（gitleaks の CI）より強い。後から見つけた時には、もう外に出ている。

### 直していないこと

- gitleaks を push の前に動かす仕組み（pre-commit のフック）。CI で見つけた時には、ブランチは GitHub にある
- web の下の層に残る npm CLI（約 24 MB）。消すには、npm のないベース（distroless など）に変える
- BuildKit の provenance に署名を付ける（cosign で手元の鍵、または公開の Sigstore）

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| private リポジトリで有料の機能がないか | secret scanning・CodeQL・artifact attestations は、個人の private では使えない。依存グラフ・Dependabot・SBOM の書き出しは無料（1） |
| secret scanning | public では最初から有効で、検査値の合う PAT と AWS の鍵を push の前に止めた。private では gitleaks を CI に入れ、履歴の 6 件は全部秘密ではなかった（2） |
| CodeQL | public で 6 つの危ない書き方のうち 4 つ、Semgrep も 4 つ（重なりは 3 つ）。SNS では Semgrep が GCM の 1 件を見つけて直した（4） |
| イメージへの SBOM と provenance の添付 | BuildKit で api・web に付けた。SBOM は宣言にない同梱の依存・ベースイメージの中身まで出た。provenance は署名なしで、書き換えた作業ツリーも同じコミットになる。GitHub の attestations は署名され、改ざん・別のリポジトリを見分けた（3） |

## 後片付け

- 使い捨ての public リポジトリ `mtkhash/day30-security-lab` は、GitHub の画面から消す（gh のトークンに `delete_repo` の権限がない）。中身は [lab/](lab/) に残した
- 手元: `registry:2` のコンテナ・ビルダー `day30`・検証のイメージを消した
- `gitleaks`・`semgrep`（Homebrew）は残す
