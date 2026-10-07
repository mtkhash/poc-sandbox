# day9: Linuxのログの基礎（journald・/var/log・logrotate → コンテナ → 構造化ログ）

監視ツールを入れる前に、**ログが元々どこにどう出ているか**を押さえる。

1. Linuxサーバーでは、ログはどこに出るか
2. コンテナでは、それがどう変わるか
3. day6のアプリのログを、あとから探しやすい形（JSON）にする
4. わざと壊して、ログから原因を追う

## ステータス

完了（2026-09-29）

## 先に結論

- **ログの行き先はアプリごとに違う**。`journalctl` に出ていなくても、ログがないとは限らない
- **エラーかどうかは、ログの中身に書かないと伝わらない**。stderr（エラー用の出力）に書くだけでは、エラー扱いにならない
- **`>/dev/null 2>&1` で出力を捨てると、失敗の知らせも捨てる**。今回、これで2回失敗に気づけなかった
- **ログにリクエストIDを付けると**、1つのリクエストをnginx → apiとまたいで追える

## 用語メモ

| 用語 | 意味 |
|---|---|
| stdout / stderr | プログラムの出力口。stdoutは通常の出力、stderrはエラー用の出力 |
| journald / `journalctl` | Ubuntuなどでログを受け取って保存する仕組み（総合受付）と、それを見るコマンド |
| rsyslog | journaldが受け取ったログを、`/var/log/syslog` などのテキストファイルに書き写す仕組み |
| ログレベル | ログの重さ。err（エラー）・warning（警告）・info（情報）など。journaldでは `PRIORITY` という数字で、3=err、4=warning、6=info |
| カーネル | OSの一番奥で、CPUやメモリを実際に動かしている部分。コンテナは自分のカーネルを持たず、ホストのものを共有する |
| logrotate | ログファイルが大きくなりすぎないよう、定期的に改名・圧縮・削除する仕組み |
| ファイルを「開いている」 | プログラムは、ファイルを**名前ではなく中身**でつかんで書き続ける。名前を変えたり消したりしても、そのことに気づかない |
| 構造化ログ（JSON） | `{"level":"ERROR","msg":"..."}` のように、項目名つきで書いたログ。あとから項目で絞り込める |
| リクエストID | 1回のリクエストに付ける番号。nginxとapiのログに同じ番号を出すと、2つのログをつなげて読める |
| `jq` | JSONを絞り込んだり整形したりするコマンド |

## ステップ1: Linuxサーバーのログ

macOSにはLinuxのログの仕組みがないので、[linux/Dockerfile](linux/Dockerfile) で「Linuxサーバーのように動くUbuntuのコンテナ」を作り、EC2の代わりにした（学習用の特殊な使い方）。

```bash
cd day009/linux
docker build -t day9-linux .
docker run -d --name day9-linux --privileged --cgroupns=host \
  -v /sys/fs/cgroup:/sys/fs/cgroup:rw -p 127.0.0.1:8090:80 day9-linux
docker cp demo/demo-app.sh day9-linux:/usr/local/bin/              # 1-3で使う
docker cp demo/demo-app.service day9-linux:/etc/systemd/system/
docker exec -it day9-linux bash
export SYSTEMD_PAGER=cat   # journalctl の結果をページャー（less）を通さずに表示する
```

### 1-1. `journalctl -u` で0件でも、エラーはある

```bash
systemctl --failed                  # 失敗したサービス → systemd-modules-load
journalctl -u systemd-modules-load  # サービス名で探す → -- No entries --
journalctl -p err -b                # エラー以上を全部探す → 出る
```

- **見るところ**: サービス名で探すと0件なのに、エラーで探すと出てくる
- **理由**: `-u` は、journaldがあとから付ける「どのサービスか」の情報で探す。このプログラムはすぐ終了したので、その情報が付かなかった
- **分かったこと**: 困ったら、まず `journalctl -p err -b`（今回の起動以降のエラー）で全体を探す

失敗の原因は、カーネルの部品（モジュール）を読み込もうとしたこと。コンテナにはカーネルがないので失敗して当然。`dmesg`（カーネルのログ）を見ると、中身はUbuntuではなくDocker Desktopの裏で動くLinux（`linuxkit`）のものだった。

### 1-2. nginx と sudo では、ログの行き先が違う

```bash
curl -s localhost/ >/dev/null; curl -s localhost/nope >/dev/null
tail -2 /var/log/nginx/access.log   # 200 と 404 が出る
journalctl -u nginx                 # 起動の記録しかない

useradd -m alice && echo 'alice:pass' | chpasswd
su - alice -c "echo pass | sudo -S ls"
grep sudo /var/log/auth.log         # alice : user NOT in sudoers ; ... COMMAND=/usr/bin/ls
journalctl -t sudo                  # 同じ内容が出る
```

```
nginx      ──自分で直接書く──────────────────→ /var/log/nginx/access.log
sudo・su   ──→ journald ──→ rsyslog（書き写す）──→ /var/log/auth.log
                  └ journalctl でも見える
```

- **分かったこと**: nginxのアクセスは `journalctl` には出ない。アプリが自分でどこに書いているかを知っておく必要がある
- 404は `error.log` には出ない（nginxにとっては正常な動作なので）
- `auth.log` には、sudoを断られたことまで「誰が・何をしようとしたか」つきで残る

### 1-3. stderr に書いても「エラー」にならない

[linux/demo/demo-app.sh](linux/demo/demo-app.sh) は、画面に文字を出すだけのアプリ。systemdがその出力をjournaldに流す。

```bash
chmod +x /usr/local/bin/demo-app.sh
systemctl daemon-reload && systemctl start demo-app
journalctl -u demo-app -p warning   # warning以上だけ
```

| スクリプトの書き方 | 出た？ |
|---|---|
| `echo "tick"`（stdout） | 出ない |
| `echo "<4>slow response"`（行頭に `<4>` ＝ warning） | **出る** |
| `echo "db connection failed" >&2`（**stderr**） | **出ない** |
| `echo "<3>giving up" >&2`（行頭に `<3>` ＝ err） | **出る** |

- **見るところ**: stderrに書いた `db connection failed` が出てこない
- **理由**: systemdはstdoutとstderrを1本にまとめてjournaldに渡すので、区別が消える。レベルは行頭の `<N>` があればその値、なければinfo（6）になる
- **分かったこと**: エラーなら、**ログの中身に「エラーだ」と書く**必要がある（ステップ3の動機）

### 1-4. `rm` しても、ディスクが空かない

```bash
head -c 50M /dev/urandom | base64 >> /var/log/nginx/access.log   # 68MBのゴミを足す
df -m /                       # Used をメモ
rm /var/log/nginx/access.log
df -m /                       # 減らない
ls -l /proc/$(pgrep -f "nginx: worker" | head -1)/fd | grep access   # ... (deleted)
nginx -s reopen               # 「ログを開き直して」とnginxに合図
sleep 1; df -m /              # 68MB減る
```

```
rm の後:     nginx ──→ 中身（68MB）   ← 名前は消えたが、nginxがまだつかんでいる
reopen の後: nginx ──→ 新しい access.log
                       古い中身は誰もつかんでいない → 本当に消える
```

- **分かったこと**: `rm` が消すのは名前だけ。プログラムが開いている間は、中身はディスクに残る
- `df -h` だと単位が粗く（GB単位）、68MBの変化が見えない。`df -m`（MB単位）で見る
- `nginx -s reopen` は合図を送るだけですぐ戻るので、直後の `df` ではまだ減っていないことがある

### 1-5. logrotate が、エラーも出さずに壊れていた

logrotateは「`access.log` を `access.log.1` に改名 → nginxに開き直させる」という2段階で動く（設定は `/etc/logrotate.d/nginx`）。

```bash
for i in 1 2 3; do curl -s localhost/ >/dev/null; done
logrotate -f /etc/logrotate.d/nginx    # -f: 今すぐ回す
for i in 1 2 3; do curl -s localhost/ >/dev/null; done
ls -l /var/log/nginx/                  # access.log は 0、access.log.1 が 258 → 516 に増える
```

- **見るところ**: 新しいアクセスが、改名された古い `access.log.1` に書かれている
- **理由**: 2段目の「開き直させる」が失敗していた。Docker公式のUbuntuには `/usr/sbin/policy-rc.d`（中身は `exit 101` ＝ サービスの操作を全部断る）があり、これに断られていた。しかも設定ファイルが `>/dev/null 2>&1` で出力を捨てていたので、何も表示されなかった

さらに、**自然には直らない**:

```
nginxは .1 に書き続ける → access.log はずっと空
→ logrotateは notifempty（空なら回さない）設定なので何もしない
→ 回さないので「開き直させる」処理も走らない → 最初に戻る
```

`policy-rc.d` を消してもこのままで、手で1回 `nginx -s reopen` してから、ようやく正常に回った。

- **分かったこと**: ローテーションの後に、**`.1` のサイズが増え続けていないか**を見れば気づける
- `policy-rc.d` はコンテナ特有だが、「開き直させる処理が静かに失敗する」ことは本物のサーバーでも起こりうる

journald自身は、自分で容量を管理している（既定でディスクの10%まで。`journalctl --disk-usage` で確認）。logrotateの対象は、アプリが自分で書くテキストファイル。

### 後片付け

```bash
exit
docker rm -f day9-linux
```

## ステップ2: コンテナのログ

day6を `docker compose up` して、コンテナではログがどうなっているかを見た。

- **nginx**: 公式イメージでは、`/var/log/nginx/access.log` が「画面出力（stdout）」へのリンクになっている。設定はステップ1と同じまま、出力先だけ差し替えている。そのため `docker logs` で見える
- **`docker logs` の正体**: Dockerがstdout/stderrを受け取り、JSONファイルに保存している。**既定では大きくなり続ける**ので、[compose.yaml](../day006/compose.yaml) に「10MBで切り替え、3世代まで残す」設定（`max-size`・`max-file`）を入れた
- **api**: リクエストごとのログを出していなかった。404やDBエラーが起きても、どのリクエストのことか分からない

## ステップ3: 構造化ログ（day6を変更）

day6のapiのログを、Goの `log/slog` でJSONにした。

**JSONにするだけでは足りなかった**: 既存のログをそのままJSONにすると、レベルがすべてINFOになる（ステップ1-3と同じ問題）。そこで、ログを書く場所ごとにレベルを指定し直した。

変えたこと:

| 場所 | 内容 |
|---|---|
| [api/logging.go](../day006/api/logging.go)（新規） | 1リクエストにつき1行、結果（パス・ステータス・かかった時間・リクエストID）を出す。500番台はERROR、それ以外はINFO |
| [api/main.go](../day006/api/main.go)・[handler.go](../day006/api/handler.go) | エラーのログを `slog.ErrorContext(...)` に変え、ERRORレベルとリクエストIDが付くようにした |
| [web/nginx.conf](../day006/web/nginx.conf) | nginxのアクセスログもJSONにした。nginxが作ったリクエストIDを、apiに渡すようにした |

結果、同じリクエストのログが、nginxとapiで**同じ `request_id`** になった:

```json
{"time":"...","request_id":"91561922abfafa1a6c6b8f4b2ee85237","uri":"/AEI8uU","status":302,"request_time":0.005,...}
{"time":"...","level":"INFO","msg":"request","path":"/AEI8uU","status":302,"duration_ms":3.528,"request_id":"91561922abfafa1a6c6b8f4b2ee85237"}
```

1行目がnginx、2行目がapi。

（今の [api/logging.go](../day006/api/logging.go) には、day10で足した `traceHandler` も入っている。day9で足したのはそれ以外の部分）

## ステップ4: 壊して調べる

day6を3通りに壊し、ログを `jq` で調べた。

```bash
cd day006
docker compose logs --no-color --no-log-prefix api > api.log
docker compose logs --no-color --no-log-prefix web | grep '^{' > web.log

jq -c 'select(.level=="ERROR" and .msg!="request")' api.log                # apiのエラーの原因
jq -r .status web.log | sort | uniq -c                                       # ステータスごとの件数
cat web.log api.log | jq -c --arg id <request_id> 'select(.request_id==$id)' # 1つのIDで両方を並べる
```

| 壊し方 | nginx | api | 分かったこと |
|---|---|---|---|
| DBを止める | 500 | ERROR `no such host` | 止まったコンテナは名前でも引けなくなる |
| DBを固まらせる（`docker compose pause db`） | 500、5秒かかった | ERROR `context deadline exceeded`（5秒で打ち切り） | 1つのIDで、nginx側の「5秒」とapi側の原因が並ぶ |
| apiを止める | 502 | **何も出ない** | apiに届いていないので、apiのログには残らない。原因はnginxのエラーログにしかない |

### 自分でも出力を捨てて失敗を見逃した

apiを戻すために `docker compose start api >/dev/null 2>&1` を実行したが、実は失敗していた。出力を捨てずにやり直すと:

```console
$ docker compose start api
dependency failed to start: container day6-db-1 is unhealthy
```

DBを固まらせた影響で、DBがまだ「不調」と判定されていて、apiの起動が止められていた。数秒待ってから起動したら戻った。ステップ1-5のlogrotateと同じ「出力を捨てると、失敗も捨てる」。

## まとめ: どこにログが出るか

| 環境 | アプリの書き方 | 見る場所 |
|---|---|---|
| Linuxサーバー（EC2など） | ファイルに書く（nginx）/ stdoutに書く（systemdのサービス） | `/var/log/*`・`journalctl` |
| コンテナ（day4・day6） | stdout / stderr | `docker logs`・`docker compose logs` |
| Fargate / Cloud Run（day5） | stdout / stderr | CloudWatch Logs / Cloud Logging |

アプリは**stdoutに書き、集めるのは外の仕組みに任せる**と、置き場所が変わってもアプリを変えずに済む。

## 今回やらなかったこと

- **ログ基盤に送る**: 今回の `jq` を、LokiやCloud Loggingの検索に置き換える
- **apiが止まった時もIDで追えるようにする**: nginxのエラーログには `request_id` が付かない。OpenTelemetry（トレース）で補う（→ day10）
- **Cloud Logging向けの名前に合わせる**: `level` を `severity` にすると、Cloud Runでレベルとして扱われる

## 後片付け（2026-09-29）

```bash
cd day006 && docker compose down   # コンテナとネットワークを削除（DBのデータは残す）
```

DBのデータ（`day6_db-data`）も消すなら `docker compose down -v`。
