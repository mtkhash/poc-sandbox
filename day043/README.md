# day43: レプリケーションと冗長化（PostgreSQL）

## ステータス

完了

PostgreSQL 17 の primary・昇格用の standby（ha）・参照用の standby（replica、昇格させない）で、非同期の遅れ・同期の重さ・primary が落ちた時の昇格と消える書き込みを確かめる。day44 の CockroachDB と比べる相手にする。使い捨ての実験なので `day043/` の中に置く。

## まとめ

```
primary ──同期──▶ ha（落ちた時の代わり）
   └────非同期──▶ replica（読むだけ。昇格させない）
```

| 分かったこと | 数字 |
|---|---|
| コピーは速くても、書いた直後に読むとほぼ毎回古い | 遅れ 0.3 ms でも 93〜98% が古い |
| 同期にすると、落ちても消えない。代わりに少し重く、ha が切れると書けなくなる | 1件 +0.2 ms・件/秒 約3割減。非同期では 1.1万〜1.4万件が消え、同期は 0 件 |
| 同期で守られるのは同期の相手（ha）だけ。replica は古いまま | replica を 2 ms 遅らせると `remote_apply` でも 99% が古い |
| 昇格そのものは一瞬。止まる時間は「本当に落ちたか」を待つ時間で決まる | `pg_promote()` 0.1 秒、Patroni の自動の昇格は 19〜29 秒（ttl は最短 20 秒） |
| 落ちても「書けたか分からない」は残る | 同期でも、エラーが返ったのに残っていた書き込みが毎回 1〜7 件 |

なので、書いた人の読み取りは primary へ向け、書き込みはやり直しても重複しないようにする（day42 と同じ冪等）。

## 進め方

1=非同期の遅れと書いた直後に読むと古い、2=ha を同期にした時の重さと replica の古さ、3=primary を落として ha を手で昇格・消えた書き込み・replica が付いていけるか、4=Patroni＋etcd で自動の昇格とアプリの再接続、5=まとめ。

```sh
docker compose up -d   # primary（:5443）・ha（:5444）・replica（:5445）。standby は初回に pg_basebackup -R -C -S <名前>
go run ./step1               # 1件書いて、すぐ ha で読む ×1000
go run ./step1 -writers 8    # 裏で 8 接続が書き続ける間に同じことをする
go run ./step2               # synchronous_standby_names = 'ha' にし、synchronous_commit を5つ切り替える
./step3/run.sh 3 0           # 書いている最中に primary を docker kill → ha を pg_promote()。local・on × replica のつなぎ先（primary・ha）× 3回
./step3/run.sh 3 1s          # kill の前に ha だけを 1 秒ネットワークから外す
docker compose down -v

# ステップ4: etcd・Patroni＋PostgreSQL 3台・HAProxy（:5450 書く・:5451 読む）
docker compose -f step4/compose.yaml up -d --build
docker exec step4-pg1-1 psql -U postgres -c "CREATE DATABASE lab"
go run ./step4 -scenario kill        # primary のコンテナを止める（pgkill・partition もある）
docker exec step4-pg3-1 patronictl -c /tmp/patroni.yml list
```

primary の healthcheck は `pg_isready -h 127.0.0.1`（TCP）にする。ソケットで見ると、初期化のスクリプトを流す仮のサーバーの間に healthy になり、standby の pg_basebackup が失敗する。

## ステップ1: 非同期の遅れと、書いた直後に読むと古い

[step1/main.go](step1/main.go): primary に1行 INSERT し、確定が返ったらすぐ standby で同じ id を読む。見えなければ見えるまで読み直す。1,000回 × 3回（負荷ありは2回）。

| | 予想 | 結果 |
|---|---|---|
| すぐ読んで見えなかった | 2〜3割 | 93〜98% |
| 確定から standby で見えるまで | — | 中央値 0.32 ms・最大 1.9 ms |
| 裏で 8 接続が書く時（9,600 件/秒） | 数 ms | 見えるまで中央値 0.8 ms・最大 4.5 ms、`replay_lag` 0.7〜0.8 ms、primary との差 約 1.7 KB |
| 参考: standby の `fsync=off` | — | 見えなかった 2〜8% |

- 参考: standby との往復（`SELECT 1`）0.17〜0.31 ms、primary の INSERT 0.27 ms、standby のディスクの `fdatasync` 77 µs（`pg_test_fsync`）
- standby は、受け取った WAL を**自分のディスクに flush してから**当てる（walreceiver が flush した所までしか startup は進まない）。この flush の約 80 µs のぶん、クライアントの「確定を受け取る → standby に問い合わせる」に負ける。`fsync=off` にすると勝ち負けが逆になり、予想の割合に近づいた
- 遅れはふつう 1 ms 未満で、`replay_lag` だけを見ると問題ないように見える。それでも、書いた人がすぐ読み返すと、ほぼ毎回古い。対策は、書いた人の読み取りを primary に向けるか、次のステップの `remote_apply`

## ステップ2: ha を同期にした時の重さと、replica の古さ

[step2/main.go](step2/main.go): primary を `synchronous_standby_names = 'ha'`（ha=sync・replica=async）にし、`synchronous_commit` ごとに 1接続の INSERT 1,000回・8接続で3秒・書いた直後に ha / replica で読む（各500回、`off` は50回）。3回の範囲。括弧は確定から見えるまでの中央値。

| `synchronous_commit` | INSERT 1件（予想） | 8接続の件/秒（予想） | ha で見えない（予想） | replica で見えない（予想） |
|---|---|---|---|---|
| `off` | 0.16 ms（0.2） | 1.7万〜1.9万（1.5万） | 100%・200 ms（95%） | 100%・200 ms（95%） |
| `local` | 0.31〜0.36 ms（0.27） | 7,500〜8,800（9,600） | 87〜98%・0.35 ms（95%） | 94〜96%・0.35 ms（95%） |
| `remote_write` | 0.39〜0.40 ms（0.4） | 7,000〜7,400（7,000） | 17〜33%（50%） | 15〜29%（90%） |
| `on` | 0.52 ms（0.45） | 5,600〜5,900（6,000） | 0%（数%） | 0%（90%） |
| `remote_apply` | 0.54〜0.55 ms（0.5） | 5,800〜6,300（5,500） | 0%（0%） | 0%（80%） |
| 参考: replica だけ `recovery_min_apply_delay = 2ms` の `remote_apply` | 0.54 ms | 6,300 | 0% | 99%・2.2 ms |

- `off` は確定の時に WAL を flush しないので、WAL writer が書くまで（`wal_writer_delay` 200 ms）standby へ送られない。primary が落ちると、確定を返した最大 200 ms 分を失う
- 同期にすると1件は `local` の約1.6倍（+0.2 ms）、件/秒は約3割減。待つ間にほかの接続のコミットがまとめて flush される（グループコミット）ので、件/秒の落ち方は1件の遅れより小さい
- `on` でも ha の古さは 0% だった。flush の後すぐ当てるので、間が往復より短い。保証は `remote_apply` だけ
- replica は同期の相手ではないが、同じ WAL を同時に受け取り、同じ VM で同じ速さで当てるので、ha を待つ間に追いついていた。replica の当てるのを 2 ms 遅らせると `remote_apply` でも 99% が古い。同期で守られるのは同期の相手だけで、参照用の読み取りは「書いた人は primary へ」が要る

## ステップ3: primary を落として ha を手で昇格させる

[step3/main.go](step3/main.go)（[run.sh](step3/run.sh) で毎回立て直す）: 8接続で2秒書いた所で primary を `docker kill` し、ha を `pg_promote()` で昇格させる。書き手は自分で id を振り、確定を受け取った id が新しい primary にない数（消えた）と、エラーで終わった最後の1件（8接続で8件）が新しい primary にある数（幽霊）を数えた。replica は、(a) primary に直接つなぎ、昇格の後に `primary_conninfo` を ha に直す、(b) ha の下につなぐ（カスケード、`REPLICA_UPSTREAM=ha`）。各3回。

| | 消えた（予想） | 幽霊 / 8件（予想） | (a) 直接の replica（予想: 3回のうち1〜2回付いていけない） | (b) カスケード（予想: 毎回付いていける） |
|---|---|---|---|---|
| `local`・kill だけ | 0〜4 件（0〜10） | 0（0〜数） | 3/3 付いていけた（0.2 秒） | 3/3（すぐ） |
| `on`・kill だけ | 0（0） | 1〜6（数件） | 3/3 付いていけた（0.1〜0.2 秒） | 3/3（すぐ） |
| `local`・ha を 1 秒外してから kill | 1.13万〜1.38万 件 | 0 | 3/3 付いていけない | 3/3（57.5〜57.8 秒） |
| `on`・ha を 1 秒外してから kill | 0 | 1〜7 | 3/3 付いていけない | 3/3（57.5〜57.7 秒） |

- `pg_promote()` は毎回 0.10〜0.11 秒で、すぐ書けた。止まった時間の大半は、落ちたと気づいて昇格を決めるまで（ここでは kill の直後にプログラムが決めた）
- `docker kill` はプロセスを止めるだけで、OS は生きている。送信のバッファに入った WAL は standby に届くので、`local` でも消えたのは 0〜4 件だった。マシンや回線ごと失う時は、ha を外してから kill した方に近い
- ha が切れている間、`local` の primary は書き続けて確定を返す（2秒で 1.2万〜1.4万件）。その全部が昇格で消えた。`on` は ha を待って書き込みが止まり（外す操作が効くまでの約 300 件だけ確定）、消えたのは 0 件。同期にすると、同期の相手が落ちた時に書けなくなる
- 幽霊（エラーが返ったのに新しい primary にある）は `on` で毎回出た。primary が ha に送ってから、確定を返す前に落ちた分。冗長にしても、書き手は「書けたか分からない」を受け取るので、やり直しても重複しないように冪等にする（day42 ステップ4 と同じ）
- (a) は、ha が切れていた間も replica が primary から WAL を受け取り、ha より 336 バイト〜2 MB 先に進んでいた。replica のログは `new timeline 2 forked off current database system timeline 1 before current recovery point` で、新しい primary に付いていけない。取り直すか、`pg_rewind` で巻き戻すことになる
- (b) は replica が ha より先に進めないので、毎回付いていけた（`new target timeline is 2`）。ha を外すと replica との接続が死んだまま残り、`wal_receiver_timeout`（既定 60 秒）で切れるまで待った

## ステップ4: Patroni＋etcd で自動の昇格

[step4/](step4/): [compose.yaml](step4/compose.yaml)・[patroni.yml](step4/patroni.yml)・[haproxy.cfg](step4/haproxy.cfg)・[main.go](step4/main.go)。Patroni 4.1.5（PGDG の apt）・etcd 3.6.5・HAProxy 3.2。`synchronous_mode: true`、pg3 は `nofailover`・`nosync`（同期の相手に選ばれると、昇格できる台がなくなるため）。

```
                 etcd（/service/lab/leader = pg1、lease の TTL = ttl）
        鍵を延長 ▲         ▲ 見る          ▲ 見る
           ┌─────┴─────┐ ┌─┴─────────┐ ┌──┴────────┐
           │ Patroni   │ │ Patroni   │ │ Patroni   │ nofailover
           │ PG primary│═▶ PG sync   │ │ PG replica│◀═ WAL（primary から）
           └─:8008─────┘ └─:8008─────┘ └─:8008─────┘
                ▲ GET /primary・/replica（1秒ごと）
           HAProxy :5000（書く）・:5001（読む）◀── アプリ
           アプリ ── host=pg1,pg2,pg3 target_session_attrs=read-write ──▶ 各台へ直接
```

| 誰 | すること |
|---|---|
| etcd | リーダーの鍵を1つだけ持つ。lease の期限が切れると消える。ここでは1台なので、etcd が新しい SPOF になる（本番は3台以上） |
| Patroni（各台） | `loop_wait` ごとに見回る。primary の台は鍵を延長し、`synchronous_standby_names` を書き換える。鍵が消えたら同期の相手が鍵を取って昇格する。etcd に届かない primary は自分で降りる。戻った台は `pg_rewind` してつなぎ直す。REST（:8008）で役割を返す |
| PostgreSQL | 複製するだけ。昇格は Patroni に言われた時だけ |
| HAProxy | 判断しない。REST の `/primary` が 200 の台へ送る |
| 複数ホストの DSN | ドライバーが各台につなぎ、書けない台（`transaction_read_only`）を飛ばす |

書き手は HAProxy と複数ホストの DSN の2つ（各1接続・1秒で諦めてつなぎ直す）。各3回。

| 試したこと | 予想 | 書けなかった時間 | 各台の動き |
|---|---|---|---|
| primary のコンテナを kill（`ttl: 30`・`loop_wait: 10`） | 20〜30 秒 | 22.2〜27.1 秒 | 鍵が切れた時に sync が昇格。戻した台は `pg_rewind` して 2.5〜6.9 秒で Sync Standby に |
| primary の postgres だけを kill | 数秒・昇格しない | 2.0〜9.3 秒 | 昇格せず、Patroni がその場で起動し直した（1.2〜8.1 秒） |
| primary の台をネットワークから外す | 約10秒で降り、約30秒で別の台が昇格 | 22.9〜29.4 秒 | 元の primary が止まったのは 11.1〜17.0 秒後（`demoting self because DCS is not accessible and I was a leader`）、新しい primary は 23.3〜29.5 秒後。primary が2台の時間はなく、どちらもいない時間が 10〜12 秒 |
| `ttl: 10`・`loop_wait: 2`・`retry_timeout: 4` にして kill | 8〜10 秒 | 18.9〜20.5 秒 | etcd の lease は TTL 20 秒だった。Patroni は `ttl` を 20 秒より短くしない |

- 消えた件数は全部 0（`synchronous_mode`）
- 止まる時間は、昇格（0.1 秒）ではなく鍵の期限で決まる。kill の後の待ちは「ttl − 最後に延長してからの時間」で、`loop_wait: 10` だと 20〜30 秒、`loop_wait: 2` だと ttl のほぼ全部（18〜20 秒）
- 複数ホストの DSN は、昇格と同時（0.1 秒以内）に書けた。HAProxy は同時〜0.7 秒遅れた（1 秒ごとの確かめのため）
- 元の primary は、鍵の期限より先に（`retry_timeout` を過ぎた所で）降りる。新しい primary は期限の後に昇格するので、2台が書ける時間はない。代わりに、どちらも書けない時間ができる

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 書いた直後に standby で読むと、どれくらい古いか | 予想 2〜3割に対し 93〜98%。standby が WAL を flush してから当てるため |
| 同期にするとどれだけ重いか | 1件 +0.2 ms、件/秒 約3割減（グループコミットで落ち方が小さい） |
| 同期にすると replica の古さは消えるか | 消えない。同じ速さなら偶然追いつくだけ |
| primary が落ちた時に何件消えるか | 非同期は、ha が遅れていた分（1秒で 1.1万〜1.4万件）。同期は 0 件 |
| replica は新しい primary に付いていけるか | primary に直接つなぐと、ha より先に進んで付いていけないことがある。ha の下につなぐ（カスケード）と付いていける |
| Patroni の自動の昇格は何秒止まるか、2台が primary にならないか | 19〜29 秒。元の primary が先に降りるので、2台が primary の時間はない |

## 後片付け

`docker compose down -v`・`docker compose -f step4/compose.yaml down -v` で全部のコンテナとボリュームを消し、Patroni のイメージ（`step4-pg1` など）も消した。
