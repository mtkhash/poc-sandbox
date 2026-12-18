# day62: 送っている中身を覗く

## ステータス

完了

day61 の通り道（PostgreSQL 17・MySQL 9.7 のコンテナ）を流れるバイトを tcpdump で写し、tshark で分解して、接続・SCRAM・TLS の開始・PREPARE・MySQL の認証が何往復で何を送るかを確かめる。使い捨ての実験なので `day062/` の中に置く。tshark は Mac に入れず、[tshark/Dockerfile](tshark/Dockerfile) のコンテナを DB のコンテナのネットワークの名前空間に付けて捕まえた（pcap は Wireshark でも開ける）。

## まとめ

```
PostgreSQL: クライアントが先（Startup）。メッセージは「型1文字＋長さ4バイト＋中身」
MySQL:      サーバーが先（Greeting）。パケットは「長さ3バイト＋連番1バイト＋中身」
```

| 見るもの | 結果 |
|---|---|
| 平文の接続1本（trust） | 13パケット。サーバーの最初の返事は1パケット 433B（ParameterStatus 14個） |
| SCRAM | 3往復。パスワードは0回出る。塩は接続ごとに同じで nonce だけ変わる |
| `pg_hba` が `password` | PasswordMessage にパスワードが平文で1回 |
| TLS の開始（PostgreSQL 17） | SSLRequest の往復と、P-256 しか受けないための HelloRetryRequest で2往復余分。direct と 18 の `ssl_groups` で消える |
| pgx の既定 | 1回目だけ Parse で2往復、2回目から Bind・Execute・Sync の1往復。simple より速い |
| go-sql-driver の既定 | 毎回 PREPARE・EXECUTE・CLOSE で、`interpolateParams` の約2倍 |
| caching_sha2_password | 覚えのない1本目は公開鍵と RSA で約2.5ms、2本目は約0.5ms |

平文で流れるのは SQL・値・名前・版だけでなく、`pg_hba` や MySQL の設定次第でパスワードもある。TLS にしても、ClientHello の SNI・ALPN は見え、鍵のファイルがあれば中身を全部戻せる。往復の数は、ドライバーの既定（作り置き・チャネル結合・鍵の交換の方式）で決まっていた。

## 進め方

1=準備と平文の接続1本、2=SCRAM の往復、3=TLS の開始、4=PREPARE と手元での埋め込み、5=MySQL のハンドシェイクと caching_sha2_password、6=まとめ。

```bash
docker build -t day62-tshark tshark && docker compose up -d --wait
./step1.sh   # ほか step2〜5.sh。step3 の前に ./certs.sh。cap.sh <名前> <コンテナ> <ポート> <コマンド> で捕まえ、ts.sh <名前> で読む
```

## ステップ1: 平文の接続1本

pgx で接続 → `select 1`（simple protocol）→ 閉じる、を `127.0.0.1`（trust）で。

```
1-3   TCP の握手
4     → Startup（31B: user=app・database=lab だけ）
6     ← Authentication(Ok) + ParameterStatus×14 + BackendKeyData + ReadyForQuery（433B）
8     → Q "select 1"（14B: 51 00 00 00 0d + "select 1\0"）
9     ← RowDescription・DataRow・CommandComplete・ReadyForQuery 'I'（66B）
10    → Terminate（5B）
11-13 終わり（FIN・FIN・ACK）
```

ParameterStatus には `server_version=17.11 (Debian …)`・`scram_iterations=4096`・`standard_conforming_strings=on` などが平文で並ぶ。ReadyForQuery の `I` はトランザクションの外（`T` は中、`E` は失敗した中）。3回のうち1回だけ、クライアントの FIN が 3.8ms 後に再送された（15パケット）。

## ステップ2: SCRAM の往復

`carol` / `s3cret-day62` を作り、別のコンテナから（scram-sha-256 の行で）繋いだ。

```
→ n,,n=,r=ux8QEDOHnrCCesH+aPWbDRHC                                       client-first（名前の欄は空・nonce 24文字）
← r=<上の24文字+24文字>,s=ejtSsk1lqggc/xJsF25QXQ==,i=4096                 server-first
→ c=biws,r=<48文字>,p=oynisipGe4hJQT5SI3ZV4v0Wxx5bEdisx2i/SbJ7iMw=          client-final（biws = "n,," の base64）
← v=zOAEGQR3IGnn0U3+WOLJcBAsgd1ipAXQMR2i+ptIkhE=                          server-final ＋ Ok
```

| `pg_hba` の方法 | パケット | パスワードの出現 |
|---|---|---|
| scram-sha-256 | 17 | 0 回 |
| password | 15 | 1 回（PasswordMessage に平文） |
| md5（保存は SCRAM） | 17 | 0 回（SCRAM に格上げされる） |

- 塩は2回の接続で同じで、nonce だけが変わる。捕まえた proof は次の接続に使えないが、塩と proof が揃うと手元で総当たりを試せるので、SCRAM でも TLS が要る
- サーバーは PBKDF2 を回さない（保存しているのは StoredKey・ServerKey）。server-first から client-final までの 0.6ms がクライアントの PBKDF2、client-final から Ok までの 1.26ms は認証の後のバックエンドの準備。day61 ステップ3 の「両側で PBKDF2」は誤りだったので直した

## ステップ3: TLS の開始

[certs.sh](certs.sh) の証明書で `ssl=on`。probe は `tls.Config.KeyLogWriter` で鍵を書き出し、`tshark -o tls.keylog_file:…` で戻した。

| | 17（P-256） | 18（`ssl_groups=X25519:prime256v1`） |
|---|---|---|
| `sslnegotiation=postgres` | 29パケット | 25 |
| `sslnegotiation=direct` | 26 | 22 |

- 鍵なしで見えるのは、SSLRequest（8B）・`S`（1B）・ClientHello の SNI `pg`（direct なら ALPN `postgresql` も）・ServerHello。証明書から先は暗号で、`carol`・`select` は0回。鍵ありなら Startup・SCRAM・`select 1` が全部読める
- Go 1.27 は X25519MLKEM768 と X25519 の鍵を付けて ClientHello（1506B）を送り、17 の既定 `ssl_ecdh_curve=prime256v1` が HelloRetryRequest（99B）で P-256 を求め、ClientHello（319B）を出し直す。17 で `X25519` にすると `ECDH: could not create key` で読み直しが捨てられる。18 は x25519 を選び、ClientHello は1回
- ループバックでは接続の時間が 5.5〜11ms とばらつき、往復1回の差は時間では見えない
- pgx 5.13 は既定で `channel_binding=prefer`。TLS の中でサーバーが `SCRAM-SHA-256-PLUS,SCRAM-SHA-256` を出すと PLUS を選び、client-first は `p=tls-server-end-point,,…`（サーバーの証明書のハッシュを証明に混ぜる）。偽のサーバーが PLUS を出さなければ黙って落ちるので、確実にするなら `channel_binding=require`

## ステップ4: PREPARE と手元での埋め込み

`select $1::int + 1`（41）を2回と、`select $1::text`（`O'Reilly`）。

| ドライバーと形 | 流れるもの |
|---|---|
| pgx の既定（`CacheStatement`） | 1回目: Parse・Describe・Sync → ParseComplete・ParameterDescription・RowDescription・ReadyForQuery、Bind・Execute・Sync。2回目: `stmtcache_9d95…` の名前で Bind・Execute・Sync だけ。41 はバイナリ `00000029`、文字はテキスト |
| pgx の simple | `select  '41' ::int + 1`・`'O''Reilly' ::text` の Query |
| go-sql-driver の既定 | 毎回 COM_STMT_PREPARE（22）→ EXECUTE（23）→ CLOSE（25）、stmt_id 1・2・3。中身のあるパケット 23 |
| `interpolateParams=true` | COM_QUERY（3）で `select 41 + 1`・`'O\'Reilly'`。パケット 11 |

1000回の p50（3回の範囲）:

| | 同じマシン | Mac → Docker |
|---|---|---|
| pgx の既定 | 60〜65µs | 327〜334µs |
| pgx の simple | 69〜74µs | 338〜341µs |
| go-sql-driver の既定 | 129〜131µs | 674〜692µs |
| `interpolateParams=true` | 58〜61µs | 329〜345µs |

- pgx の作り置きは、文の解析をし直さず値もバイナリなので simple より 5〜10µs 速い。go-sql-driver の `db.Query(sql, args)` は文を覚えず、毎回作って捨てるので、同じマシンでも 2.2 倍
- エスケープは PostgreSQL が `''`（`standard_conforming_strings=on` が前提）、MySQL が `\'`

## ステップ5: MySQL のハンドシェイクと caching_sha2_password

`dave` / `s3cret-my62`。`FLUSH PRIVILEGES` でサーバーの覚えを消してから。

| 接続 | 流れ | OK までの時間 | パスワードの出現 |
|---|---|---|---|
| 平文、覚えなし | Greeting（`9.7.2`・`caching_sha2_password`・scramble）→ 応答 → `perform_full_authentication` → `request_public_key` → PEM 456B → RSA 260B → OK | 2.48ms | 0 回 |
| 平文、覚えあり | Greeting → 応答 → `fast_auth_success` ＋ OK | 0.55ms | 0 回 |
| `tls=…`（鍵のファイル付き）、覚えなし | Greeting → SSL Request 36B → TLS 1.3 → 中で平文のパスワード | ― | 鍵なし 0 回・鍵あり 1 回 |

- RSA を受けてから OK までの 1.8ms は、サーバーの RSA の復号。覚えは再起動と `FLUSH PRIVILEGES` で消えるので、再起動の直後は全部の接続がこの道を通る
- go-sql-driver v1.10.2 は、TLS でもソケットでもなく `serverPubKey` もなければ、設定なしで公開鍵を取りに行き、その鍵を確かめずに使う（`auth.go`。Connector/J は `allowPublicKeyRetrieval=true` が要る）
- MySQL の TLS も HelloRetryRequest で P-256 を求め、CertificateRequest（クライアントの証明書）を毎回尋ねるので、返事が 2193B と大きい

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 接続1本で何がどの順に流れるか | 13パケット。Startup 31B、サーバーの返事 433B に ParameterStatus 14個、Query 14B と返事 66B |
| SCRAM はパスワードを流さないか | 流さない（0回）。3往復で、塩は同じ・nonce は毎回違う。`password` の行なら平文で流れる |
| TLS は何を見せ、何往復かかるか | SNI・ALPN だけ見える。17 では SSLRequest と HelloRetryRequest で2往復余分、direct と 18 で消える。鍵のファイルで全部戻せる |
| PREPARE と手元での埋め込みは往復と速さがどう違うか | pgx は作り置きで2回目から1往復・simple より速い。go-sql-driver の既定は毎回2往復で約2倍 |
| MySQL の認証は何往復か | 覚えありは fast auth の2往復、覚えなしの平文は公開鍵と RSA で4往復・約2ms 重い |

## 後片付け

`docker compose --profile pg18 down -v` でコンテナとボリュームを消し、`docker rmi day62-tshark` でイメージを消した。pcap と鍵のファイル（`cap/`）・証明書（`certs/`）・バイナリは `.gitignore` で残さない。
