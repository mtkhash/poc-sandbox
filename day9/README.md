# day9: Linuxのログの基礎（journald・/var/log・logrotate → コンテナ → 構造化ログ）

監視ツール（OpenTelemetry・Loki・Sentryなど）を入れる前に、**ログが元々どこにどう出ているか**を押さえる。まずLinuxサーバーのログ（`/var/log`・`journalctl`・logrotate）を触り、次にコンテナではそれがstdoutに置き換わる仕組み（`docker logs`・ロギングドライバ）を見て、最後にday6のGo APIとnginxのログをJSON（構造化ログ）にし、リクエストIDでつなげて、壊した時に `jq` で原因を追えるようにする。

## ステータス

完了（2026-09-29）: Linuxホストのログ・コンテナのログ・day6の構造化ログ（slog + nginxのJSONログ + リクエストID）・壊して調べる・まとめまで実施。

## 進め方

1. **Linuxホストのログ**: systemdをPID 1で動かすUbuntuコンテナ（EC2/GCEの代わり）で、`journalctl`・`/var/log`（`syslog`・`auth.log`・nginx）・`dmesg`・logrotateを触る
2. **コンテナのログ**: day6で、`docker logs` が何を読んでいるか（nginxの `access.log` の正体、json-fileドライバの実体ファイル）を見る
3. **構造化ログ**: day6のGo APIを `log/slog` のJSON出力にし、リクエストごとのログを追加。nginxのアクセスログもJSONにして、リクエストIDでweb → apiをつなぐ
4. **壊して調べる**: DB停止・DBが固まる・api停止を起こし、`jq` で原因を追う
5. **まとめ**

## ステップ1: Linuxホストのログ（2026-09-29）

手元はmacOSなので、[linux/Dockerfile](linux/Dockerfile) で「systemdをPID 1で動かすUbuntu 26.04」を作り、VMの代わりにした（本来コンテナは1プロセスが基本で、これは学習用の使い方）。

```bash
cd day9/linux
docker build -t day9-linux .
docker run -d --name day9-linux --privileged --cgroupns=host \
  -v /sys/fs/cgroup:/sys/fs/cgroup:rw -p 127.0.0.1:8090:80 day9-linux
docker exec -it day9-linux bash
```

### `journalctl -u` で0件なのに、エラーは出ている

起動直後、`systemctl is-system-running` が `degraded` だった。失敗したのは `systemd-modules-load`（カーネルモジュールの読み込み。コンテナはホストのカーネルを共有するので失敗して当然）。ところが:

```console
$ journalctl -u systemd-modules-load
-- No entries --
$ journalctl -p err -b
Sep 29 09:48:00 e4b5436544fe systemd-modules-load[29]: Failed to initialize libkmod context: Operation not supported
```

`-o verbose` でフィールドを見ると、このエントリには `_SYSTEMD_UNIT`（どのサービスか）も `_COMM`（コマンド名）も**付いていなかった**。`_` で始まるフィールドはjournaldが送り主の `/proc/<PID>` を読んで付けるもので、失敗してすぐ終了したプロセスは読む前に消えている。`-u` は `_SYSTEMD_UNIT` で絞るので0件になる。本人が名乗る `SYSLOG_IDENTIFIER` は残るので、`journalctl -t systemd-modules-load` なら出た。**「`-u` で出ない = ログがない」ではない**。まず `-p err -b`（今回の起動以降のエラー以上）で全体から探すのが確実。

### `dmesg` / `kern.log` はホストのカーネルのもの

`/var/log/kern.log` が起動直後から41KBあった。中身は `Linux version 6.5.11-linuxkit`、つまりDocker DesktopのVMのカーネルの起動ログ。コンテナにはカーネルがないので、`--privileged` のコンテナから見える `dmesg` はホスト（VM）のもの。

### どこにログが出るかはアプリ次第

| 対象 | ログの行き先 | 見る場所 |
|---|---|---|
| nginx | 自分で `/var/log/nginx/access.log`・`error.log` に書く | ファイル。`journalctl -u nginx` には起動・停止の記録しか出ない |
| sshd・sudo・su・useradd | syslog（authファシリティ）→ journald → rsyslog | `/var/log/auth.log`（存在しないユーザーでのSSH試行、sudoで許可されていないコマンドの実行まで残る） |
| 自作のサービス（stdout/stderrに書くだけ） | systemdがjournaldにつなぐ | `journalctl -u demo-app` と、rsyslog経由で `/var/log/syslog` にも |

Ubuntuでは journald が一次の受け口で、rsyslog がそれを `/var/log/syslog`・`auth.log` などのテキストに書き写している（同じ内容が両方にある）。nginxの404は `access.log` に記録されるだけで `error.log` は空だった（既定の設定が `try_files ... =404` なので「ファイルを開けなかった」というエラーにならない）。

### stderrに書いても「エラー」にはならない

[linux/demo/demo-app.sh](linux/demo/demo-app.sh) は、stdoutとstderrに書くだけのスクリプト。systemdのサービスにして `journalctl -o json` で見ると:

| 書き方 | `PRIORITY` | `-p warning` で出るか |
|---|---|---|
| `echo "tick"`（stdout） | 6（info） | 出ない |
| `echo "db connection failed" >&2`（stderr） | **6（info）** | **出ない** |
| `echo "<4>slow response"`（行頭に優先度） | 4（warning） | 出る |
| `echo "<3>giving up" >&2` | 3（err） | 出る |

stderrに書いた行も `PRIORITY=6`、`_TRANSPORT=stdout` で、**journalではstdoutとstderrの区別自体が消えていた**。エラーかどうかは出力先では決まらず、**ログの中身でレベルを明示する**必要がある（ステップ3の動機）。

### `rm` してもディスクが空かない

access.logに50MBためてから `rm` すると:

```console
$ df -h /   # rm の前後で変わらない（9.5G）
$ ls -l /proc/<nginxのworker>/fd | grep access
l-wx------ ... 4 -> /var/log/nginx/access.log (deleted)
```

プロセスがファイルを開いている間は、名前が消えても中身は残り、その後のログも誰も読めない場所に書かれ続ける。`nginx -s reopen`（ファイルを開き直させる合図、USR1シグナル）で初めて解放された（9.5G → 9.4G）。

### logrotateが静かに壊れていた

`/etc/logrotate.d/nginx` は「改名 → `postrotate` で `invoke-rc.d nginx rotate`（= 開き直させる）」という手順。`logrotate -f` を2回流すと、`access.log.2.gz` ができず、`access.log.1` が470 → 940バイトに**伸びていた**。

原因は、Docker公式のUbuntuイメージに入っている `/usr/sbin/policy-rc.d`（中身は `exit 101`。イメージのビルド中に `apt install` したサービスが勝手に起動しないための仕掛け）。これで `invoke-rc.d` が拒否されていたが、**終了コードは0**で、しかも `postrotate` は `>/dev/null 2>&1` で出力を捨てているので、何のエラーも出なかった。

さらに、一度こうなると自然には直らない:

1. nginxは改名後の `access.log.1` に書き続ける → `access.log` は空のまま
2. logrotateは `notifempty`（空なら何もしない）なのでローテーションを丸ごとスキップ
3. スキップしたので `postrotate` も走らず、nginxが開き直すきっかけが来ない

`policy-rc.d` を消しても直らず、手で1回 `nginx -s reopen` してから正常に回り始めた（`.1` は圧縮せず、それより古いものを `.gz` にする `delaycompress` の形）。本物のサーバーにこのファイルはないが、「postrotateが静かに失敗する」こと自体はどこでも起こりうる。**ローテーション後に `.1` が伸びていないか**で確認できる。

journald側は `/etc/systemd/journald.conf` の `SystemMaxUse=`（既定はファイルシステムの10%）などで容量を制限し、`journalctl --disk-usage`・`--vacuum-size=` で確認・削除する。

## ステップ2: コンテナのログ（2026-09-29）

day6を `docker compose up` して見ると:

- nginx公式イメージの `/var/log/nginx/access.log` は **`/dev/stdout` へのシンボリックリンク**、`error.log` は `/dev/stderr`。ステップ1と同じnginxの設定のまま、出力先だけコンテナ向けに差し替えている
- apiの出力は2行とも**stderr**（Goの `log` パッケージの既定）。Dockerはjournaldと違い、stdoutとstderrを区別して保持している（`docker logs day6-api-1 2>/dev/null` だと0行）
- apiへの404（`/nope12`）は、apiのログに一行も出ていなかった（day6はリクエストのログを出していない）

`docker logs` の実体は、Docker DesktopのVMの中の `/var/lib/docker/containers/<ID>/<ID>-json.log`（`docker inspect --format '{{.LogPath}}'`）。1行ずつ次のように包まれていた:

```json
{"log":"2026/09/29 09:50:26 保存先: PostgreSQL\n","stream":"stderr","time":"2026-09-29T09:50:26.285705722Z"}
```

`docker inspect` の `LogConfig` は `{"Type":"json-file","Config":{}}` で、**既定ではローテーションしない**。長く動かすとこのファイルが際限なく大きくなるので、[compose.yaml](../day6/compose.yaml) に `max-size: 10m`・`max-file: 3` を3サービス共通（YAMLのアンカー `x-logging`）で入れた。

## ステップ3: 構造化ログ（2026-09-29）

### 切り替えるだけでは足りない

まず `slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))` だけを入れてDBを止めると:

```json
{"time":"...","level":"INFO","msg":"FATAL: terminating connection due to administrator command (SQLSTATE 57P01)"}
```

`slog.SetDefault` は既存の `log.Println` もJSONにしてくれるが、**レベルはすべてINFO**になる。どのリクエストで起きたのかも分からない。ステップ1の「stderrに書いてもinfo扱い」と同じ問題。

### 変更内容（day6）

| ファイル | 変更 |
|---|---|
| [api/logging.go](../day6/api/logging.go)（新規） | `withRequestLog`: 1リクエスト1行（method・path・status・bytes・duration_ms・request_id）。5xxはERROR、それ以外はINFO（4xxは利用者側の誤りなのでアラートの対象にしない）。`contextHandler`: contextに入れたrequest_idを、そのcontextで書いたすべてのログに自動で付ける |
| [api/main.go](../day6/api/main.go)・[handler.go](../day6/api/handler.go) | `log.Println` / `log.Fatal` をすべて `slog.Info` / `slog.ErrorContext(r.Context(), "...", "err", err)` に置き換え。出力先をstderrからstdoutへ |
| [api/logging_test.go](../day6/api/logging_test.go)（新規） | 500の時に原因とリクエストの2行がERROR・同じrequest_idになること、404はINFOでIDを自分で発行すること |
| [web/nginx.conf](../day6/web/nginx.conf) | `log_format json escape=json` でアクセスログをJSONに（`request_time`・`upstream_status`・`upstream_response_time` も出す）。`proxy_set_header X-Request-ID $request_id` でnginxが発行したIDをapiに渡す |
| [compose.yaml](../day6/compose.yaml) | ログのローテーション（ステップ2） |

結果、同じリクエストがwebとapiで同じIDになった。レスポンスヘッダーにも `X-Request-Id` が返るので、利用者から「このIDでエラーになった」と聞けばそのまま検索できる。

```json
{"time":"2026-09-29T09:52:29+00:00","request_id":"91561922abfafa1a6c6b8f4b2ee85237","method":"GET","uri":"/AEI8uU","status":302,"request_time":0.005,"upstream_status":"302","upstream_response_time":"0.004",...}
{"time":"2026-09-29T09:52:29.037208876Z","level":"INFO","msg":"request","method":"GET","path":"/AEI8uU","status":302,"bytes":47,"duration_ms":3.528,"request_id":"91561922abfafa1a6c6b8f4b2ee85237"}
```

`/`（Reactの画面）のようにnginxだけで返したものは `upstream_status` が空で、apiには行が出ない。既存のGoのテストとday8のE2E（5本）はそのまま通った。

## ステップ4: 壊して調べる（2026-09-29）

①DB停止（`docker compose stop db`）②DBが固まる（`docker compose pause db`）③api停止、を起こしてから `jq` で調べた。

```bash
docker compose logs --no-color --no-log-prefix api > api.log
docker compose logs --no-color --no-log-prefix web | grep '^{' > web.log   # nginxのエラーログ（JSONでない行）を除く

# 原因のログだけ（リクエストの行を除いたERROR）
jq -c 'select(.level=="ERROR" and .msg!="request") | {msg, err: (.err|split("\n")[0]), request_id}' api.log
# 1秒以上かかったリクエスト
jq -c 'select(.msg=="request" and .duration_ms>1000) | {path, status, duration_ms, request_id}' api.log
# ステータスごとの件数
jq -r .status web.log | sort | uniq -c
# 5xxのうち、apiまで届かなかったもの
jq -c 'select(.status>=500 and .upstream_status=="")' web.log
# 1つのIDでwebとapiを並べる
cat web.log api.log | jq -c --arg id <request_id> 'select(.request_id==$id)'
```

| 壊し方 | web（nginx） | api | 分かったこと |
|---|---|---|---|
| ①DB停止 | 500（`upstream_status` 500） | ERROR `lookup db on 127.0.0.11:53: no such host` | 停止したコンテナはComposeのDNSから消えるので「接続拒否」ではなく「名前が引けない」になる |
| ②DBが固まる | 500、`request_time` 5.008 | ERROR `context deadline exceeded`、`duration_ms` 5005.982 | day6で入れた5秒の期限。1つのIDで、nginxから見た5秒とapiの原因が並ぶ |
| ③api停止 | 502、`upstream_status` 空 | 何も出ない | apiに届いていないのでapiのログには残らない。原因はnginxの `error.log`（`api could not be resolved`）だけにあり、こちらはテキストでrequest_idも付かない |

### 出力を捨てて、また失敗を見逃した

③の後に `docker compose start api >/dev/null 2>&1` でapiを戻したつもりが、戻っておらず、その後の正常なリクエストも全部502だった。出力を捨てずに再現すると:

```console
$ docker compose start api
 Container day6-db-1  Error
dependency failed to start: container day6-db-1 is unhealthy
```

②で `pause` している間にDBのhealthcheckがタイムアウトして `unhealthy` になり、再開直後もまだ `unhealthy` のままだったので、`depends_on: condition: service_healthy` を満たせずapiの起動が拒否されていた。数秒後に `healthy` に戻ってから起動したら200に戻った。**ステップ1のpostrotateとまったく同じ「出力を捨てたせいで失敗に気づけない」**を、自分のコマンドでもやってしまった。

## ステップ5: まとめ（2026-09-29）

### 「どこに出ているか」の対応表

| 環境 | アプリの書き方 | 集める仕組み | 見る場所 |
|---|---|---|---|
| Linuxサーバー（day3のEC2/GCE） | ファイルに書く（nginx）/ stdoutに書く（systemdのサービス）/ syslog | journald・rsyslog・logrotate | `/var/log/*`・`journalctl` |
| コンテナ（day4・day6） | stdout / stderr | Dockerのロギングドライバ（json-file） | `docker logs`・`docker compose logs` |
| Fargate / Cloud Run（day5） | stdout / stderr | awslogsドライバ / Cloud Runの標準 | CloudWatch Logs / Cloud Logging |

どの環境でも「アプリはstdoutに書き、集めるのは外の仕組み」に寄せると、アプリ側は変えずに置き場所だけ差し替えられる。Cloud LoggingはJSONの行を構造化ログとして解釈する（`severity` などのフィールド名を合わせるとレベルとして扱われる）ので、今回のJSON化はそのままクラウドでも効く。

### 今回見えたこと

- **レベルは出力先ではなく中身で明示する**: journaldはstdout/stderrを区別せず、`slog.SetDefault` も既存のログをINFOにする。「stderrだからエラー」はどこでも通用しない
- **ログは「探せる形」にしないと意味がない**: day6のapiはリクエストのログを出しておらず、404もDBエラーも「どのリクエストか」が分からなかった。1リクエスト1行 + request_id で、webとapiを1本につなげて追えるようになった
- **ログの外側にも落とし穴がある**: `rm` しても空かないディスク、静かに止まるlogrotate、ローテーションしない既定のjson-file。どれも「ログが出ている」だけでは気づけない
- **出力を捨てると、失敗も捨てる**: postrotateの `>/dev/null 2>&1` と、自分の `docker compose start api >/dev/null 2>&1`。終了コードも0だったり見ていなかったりで、結果（`.1` が伸びる・502が続く）から逆算するまで気づけなかった

### 今回やらなかったこと（次の発展候補）

- **nginxのエラーログにrequest_idを付ける**: `error_log` は書式を変えられない。502の原因を1本のIDで追うには、OpenTelemetryのトレースか、nginxのアクセスログ側に `$upstream_addr` などを足して補う
- **ログ基盤に送る**: 今回の `jq` をLoki（LogQL）・Cloud Logging・CloudWatch Logs Insightsのクエリに置き換える。アイデアメモの「OpenTelemetry + LGTM」でtrace IDとrequest_idをそろえる
- **Cloud Logging向けのフィールド名**: `level` → `severity`、`msg` → `message` にすると、Cloud Runにデプロイした時にレベルで絞り込める（slogの `ReplaceAttr` で変えられる）
- **journaldの永続化・転送**: `Storage=persistent`、リモートへの転送（`systemd-journal-remote`）

## 後片付け（2026-09-29）

```bash
docker rm -f day9-linux && docker rmi day9-linux   # ステップ1のUbuntu
cd day6 && docker compose down                     # コンテナとネットワークを削除（ボリュームは残す）
```

- 残したもの: day6のDBのボリューム（`day6_db-data`）。不要なら `docker compose down -v` で消せる
