# day75: GitHub Actions 以外の CI ＋ Postman CLI ＋ Dev Containers

SNS の Go の API（`products/sns/api`）の同じパイプライン（gofmt → vet → PostgreSQL を横に立てた `go test -race` → イメージを作る）を、GitHub Actions・GitLab CI/CD・CircleCI・Cloud Build で書いて比べる。クラウドで動かすのは GitHub Actions と Cloud Build だけで、GitLab と CircleCI は手元の再現の道具で流す（アカウントを作らない）。

1=4つの書き方で書いて手元で流す、2=時間とキャッシュ、3=クラウドへの認証、4=Postman CLI をパイプラインに、5=Dev Containers、6=まとめと片付け

## ステータス

進行中

## ステップ1: 同じパイプラインを4つの書き方で

定義: [ci/github-actions.yml](ci/github-actions.yml)・[ci/.gitlab-ci.yml](ci/.gitlab-ci.yml)・[ci/.circleci/config.yml](ci/.circleci/config.yml)・[ci/cloudbuild.yaml](ci/cloudbuild.yaml)。手元で流すのは [run-local.sh](run-local.sh)。

| CI | 行数（コメント・空行を除く） | 横の DB | 手元の道具 | 書き換えなしで test まで | build |
|---|---|---|---|---|---|
| GitHub Actions | 63 | `services`＋`--health-cmd`、`127.0.0.1` | act 0.2.99（第三者） | 通らない: `psql: command not found` | 届かず |
| GitLab CI/CD | 40 | `services` の alias `postgres`、待ちは自分で | gitlab-ci-local 4.77.1（第三者） | **通る**（3.3 分） | 落ちる: `tcp://docker:2375` につながらない |
| CircleCI | 56 | 2つ目のイメージ、`localhost` | なし（CLI 1.22 から `local execute` が消え、`preflight` は一時ブランチに push してクラウドで流す） | 流せない（`config validate` だけ通る） | — |
| Cloud Build | 36 | services がない。`docker run --network cloudbuild` で立てる | なし（cloud-build-local は提供終了）。本物に送った | 通る（本物。test の手順が 9 分 46 秒） | 落ちる: `--platform=$BUILDPLATFORM` が空 |

- act: 1回目は Docker Desktop のソケット（`~/.docker/run/docker.sock`）をコンテナに渡せず、セットアップで落ちた。`--container-daemon-socket -` を付けると先へ進むが、act 用の Ubuntu のイメージには、GitHub の本物の ubuntu-24.04 に入っている psql がない
- gitlab-ci-local: dind の TLS（`DOCKER_TLS_CERTDIR`）は、本物のランナーなら `/certs/client` を共有して 2376 で話す。道具はその共有をしないので、クライアントが TLS なしの 2375 を探して落ちる
- Cloud Build: `$` は Cloud Build の置き換えに使われるので、シェルの変数は `$$f` と書く。`gcr.io/cloud-builders/docker` は既定で BuildKit を使わず、`BUILDPLATFORM` が入らない。`DOCKER_BUILDKIT=1` を足した
- 行数は、services もキャッシュも「ない」Cloud Build が一番短い。手で書く手順は増えるが、SHA 固定の `uses`・`permissions`・ヘルスチェックの欄の分だけ GitHub Actions が長い

| 問い | 選んだ予想 | Claude の予想 | 結果 |
|---|---|---|---|
| 手元の道具で、書き換えなしで test まで通る数（3つのうち） | 3つとも | 2つ | **1つ**（gitlab-ci-local。CircleCI は道具がない） |
| 一番長い定義 | Cloud Build | Cloud Build | **GitHub Actions**（63 行。Cloud Build は 36 行で一番短い） |

手元の道具は「定義の読み方」を真似るが、**ランナーのイメージ（入っている物）・ソケット・dind の証明書の共有**のような、本物のランナーの側の作りまでは真似ない。落ちた所はどれも定義の誤りではなく、ランナーの側の違い。

## ステップ2: かかる時間とキャッシュ

Cloud Build は定義を変えず `--machine-type` だけ変えた。GitHub Actions は sns-api-test.yml の直近6回（gofmt＋vet＋test の手順の和）。

| | vCPU | キャッシュ | gofmt＋vet＋test | イメージの build | 待ち（受付→開始） |
|---|---|---|---|---|---|
| Cloud Build `e2-standard-2`（既定） | 2 | なし | 586 秒 | （落ちた） | 1.7 秒 |
| Cloud Build `e2-highcpu-8` | 8 | なし | **159 秒** | 66 秒 | **49.5 秒** |
| GitHub Actions `ubuntu-24.04` | 4 | setup-go | 257〜397 秒（6回） | — | — |
| うち キャッシュが当たった回 / 外れた回 | 4 | 当たり / 外れ | 307 秒 / 397 秒 | — | — |
| 手元の Mac（gitlab-ci-local） | 8 | なし | ジョブ全体で 3.3 分 | — | — |

- 2→8 vCPU で test は 3.7 分の1。時間のほとんどは、`-race` 付きの約 27 個のテストの実行ファイルのコンパイルとリンクで、コアの数に比べてほぼ縮む
- GitHub Actions のキャッシュは、Go のモジュールとコンパイル済みの包みを戻すが、`-count=1` でテストの結果は使い回さず、テストの実行ファイルのリンクも毎回する。当たっても 307 秒で、外れた時との差は 2 割ほど
- キャッシュはブランチごと: PR のブランチで作ったキャッシュは main の push から使えず、main の push は「Cache is not found」だった（day74 の PR の後）
- 既定でない機械は、用意に 49.5 秒かかった（既定は 1.7 秒）。8 vCPU の速さの一部を、待ちで払う

| 問い | 選んだ予想 | Claude の予想 | 結果 |
|---|---|---|---|
| Cloud Build を 2→8 vCPU にした時の test | 半分くらい（4〜6 分） | 1/3 くらい | **1/3.7**（586→159 秒） |
| GitHub Actions（4 vCPU・キャッシュ）と Cloud Build（8 vCPU・なし） | 同じくらい | GitHub Actions が速い | **Cloud Build が速い**（159 秒と 257〜397 秒） |

## ステップ3: クラウドへの認証（鍵のファイルと OIDC）

GitHub Actions は [day75-oidc.yml](../.github/workflows/day75-oidc.yml)（一時的）で、ID トークン → Google の STS → サービスアカウントの短命のトークン → `docker push` を、Actions の部品を使わず curl で書いた。provider の条件は `assertion.repository=='mtkhash/101projects' && assertion.ref=='refs/heads/day075'`。provider の名前（プロジェクト番号が入る）は、リポジトリの変数 `DAY75_WIF_PROVIDER` に置いた。

| 起動 | ID トークンの `ref` | STS（交換） | 結果 |
|---|---|---|---|
| day075 への push（1回目） | `refs/heads/day075` | 200 | `generateAccessToken` が 403（サービスアカウントに権限を付けて約2分後。行き渡る前） |
| 同じものを流し直し | `refs/heads/day075` | 200 | push できた |
| 手動（workflow_dispatch、day075） | `refs/heads/day075` | 200 | push できた |
| PR（pull_request） | `refs/pull/283/merge` | **400** `unauthorized_client`「rejected by the attribute condition」 | 交換できない |

- ID トークン: `exp − iat` = **300 秒**。`sub` は `repo:<持ち主>@<番号>/<リポジトリ>@<番号>:ref:refs/heads/day075`（PR は `…:pull_request`）。STS のトークンも ID トークンの残りの期限まで（`expires_in` 297 秒）、サービスアカウントのトークンは 1 時間
- PR の実行は、同じブランチのコードでも `ref` が `refs/pull/<番号>/merge` になる。ブランチで絞る条件は PR を通さない
- Cloud Build（[ci/cloudbuild-push.yaml](ci/cloudbuild-push.yaml)）: 鍵も交換も書かず `images:` だけで push できた。動いたのは Compute Engine の既定のサービスアカウントで、プロジェクト全体に `roles/editor` が付いている。定義を書ける人は、ビルドの中でプロジェクトのほとんどを変えられる

| 問い | 選んだ予想 | Claude の予想 | 結果 |
|---|---|---|---|
| GitHub の ID トークンの期限 | 1 時間くらい | 10 分以内 | **300 秒** |
| 条件 `ref==refs/heads/day075` で、同じブランチの PR から交換できるか | できる | できない | **できない**（`refs/pull/283/merge`） |

## ステップ4: Postman CLI をパイプラインに入れる

[postman-run.sh](postman-run.sh) が、動いている API に使い捨ての人と API キー（read・write）を作り、day27 の「SNS 使い始め」（11 本・13 の確かめ）を Postman CLI 1.97 で流す。キーは `--env-var` で渡し、ファイルに置かない。CI では一時的な [day75-postman.yml](../.github/workflows/day75-postman.yml)（compose で API と DB を立てる）。[bugs.sh](bugs.sh) が API に壊れを1つずつ入れて、`go test`（本物の DB つき）と Postman を流し、元に戻す。

| 壊れ | go test | Postman |
|---|---|---|
| （元からあった）day74 の片付けで `main.go` が `socialPool` を渡し忘れ、起動の直後・最初の DB の読み書きで nil のプールの panic | 通る（main の sns-api-test も通っていた） | **落ちる**（GitHub Actions でも手元でも。直した） |
| いいねの数を数え違える（SQL の `count(*)` に `AND false`） | 通る | **落ちる**: `expected { byMe: true, count: +0 } to deeply equal { count: 1, byMe: true }` |
| v1 の `Deprecation` を `X-Deprecation` と書き違える | 通る | **落ちる**: `expected undefined to match /^@\d+$/` |
| v2 の仕様の `limit` の上限を 50→100 に緩め、ハンドラーで 50 に丸める | 通る | **落ちる**: `expected response to have status code 400 but got 200` |

- go test は SQL・HTTP のつなぎ・起動の組み立て（main の配線）を、偽物の表やハンドラー単体で試すので、この4つを通した。Postman は外から見える形だけを見るので、中のどこが壊れても形が変われば落ちる。代わりに、落ちた時にどこが悪いかは教えない（ログを見て探す）
- 本物の GitHub Actions（4 vCPU）の手順の時間: イメージの build 178 秒・compose で立てる 13 秒・Postman CLI を入れる 8 秒・コレクション 3 秒。build を除けば 24 秒で、go test（257〜397 秒）よりずっと短い。build を入れると同じくらい
- Postman CLI の公式の入れ方は `curl … | sh` で、版を固定できず、中身を確かめずに流す（day7 で Actions を SHA で固定したのと逆）

| 問い | 選んだ予想 | Claude の予想 | 結果 |
|---|---|---|---|
| 3つの壊れを多く見つけるのは | go test | Postman | **Postman 3、go test 0**（元からあった起動の壊れも Postman だけ） |
| Postman を足して増える時間（build を除く） | go test より長い | go test よりずっと短い | **24 秒**（go test は 257〜397 秒） |

## ステップ5: Dev Containers で手元と CI を同じ環境にする

[products/sns/.devcontainer/devcontainer.json](../products/sns/.devcontainer/devcontainer.json): `mcr.microsoft.com/devcontainers/go:1.27`、compose の `sns_default` のネットワークに入って `db` の名前で DB に届く、psql を入れる、VS Code の Go の拡張。測ったのは [devcontainer-measure.sh](devcontainer-measure.sh)（@devcontainers/cli 0.92.0）。

| | Mac で直接 | Dev Container |
|---|---|---|
| Go の版 | 1.27.1（Homebrew） | **1.27.4**（GitHub Actions の setup-go と同じ） |
| 立てる | — | 初回 62.7 秒（イメージ 1.72 GB の pull と psql）、2回目 2.6 秒 |
| `go test -count=1 ./...`（本物の DB、26 包み） | 6.0・6.3・4.9 秒 | 80.3・6.5・4.5 秒 |

- 1回目の 80 秒は、コンテナの中の Go のモジュールとコンパイルのキャッシュが空だったから。その後は Mac と同じくらい。コンテナを作り直すとキャッシュも消えて、また 80 秒かかる
- CLI はリポジトリの根（git の根）ごと差し込み、作業の場所は `/workspaces/101projects/products/sns`
- イメージは版（`1.27`）で指していて、中の Go の版は、イメージを pull し直した時に変わる。CI とそろえ続けるなら、digest で固定するか、CI も同じイメージで流す

| 問い | 選んだ予想 | Claude の予想 | 結果 |
|---|---|---|---|
| go test（キャッシュあり）は Mac で直接と Dev Container で | 同じくらい | Mac で直接が 2 倍以上速い | **同じくらい**（4.5〜6.5 秒。ただしコンテナの初回は 80 秒） |
| 初めての `devcontainer up` | 30 秒以内 | 1〜3 分 | **62.7 秒** |
