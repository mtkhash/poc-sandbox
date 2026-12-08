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
