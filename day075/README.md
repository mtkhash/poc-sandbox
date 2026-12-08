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
