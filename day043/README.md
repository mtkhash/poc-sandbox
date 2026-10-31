# day43: レプリケーションと冗長化（PostgreSQL）

## ステータス

進行中

PostgreSQL 17 の primary・昇格用の standby（ha）・参照用の standby（replica、昇格させない）で、非同期の遅れ・同期の重さ・primary が落ちた時の昇格と消える書き込みを確かめる。day44 の CockroachDB と比べる相手にする。使い捨ての実験なので `day043/` の中に置く。

## 進め方

1=非同期の遅れと書いた直後に読むと古い、2=ha を同期にした時の重さと replica の古さ、3=primary を落として ha を手で昇格・消えた書き込み・replica が付いていけるか、4=Patroni＋etcd で自動の昇格とアプリの再接続、5=まとめ。

```sh
docker compose up -d   # primary（:5443）・ha（:5444）・replica（:5445）。standby は初回に pg_basebackup -R -C -S <名前>
go run ./step1               # 1件書いて、すぐ ha で読む ×1000
go run ./step1 -writers 8    # 裏で 8 接続が書き続ける間に同じことをする
go run ./step2               # synchronous_standby_names = 'ha' にし、synchronous_commit を5つ切り替える
./step3/run.sh 3 0           # 書いている最中に primary を docker kill → ha を pg_promote()。local・on × replica のつなぎ先（primary・ha）× 3回
./step3/run.sh 3 1s          # kill の前に ha だけを 1 秒ネットワークから外す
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
