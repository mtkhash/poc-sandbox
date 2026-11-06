# day52 全文検索（Solr・Elasticsearch・Kibana）

day51 で測れなかった、転置インデックスと BM25 の全文検索を試す。同じ 1,477 本と同じ問いで、Solr・Elasticsearch と、day51 の文字列の検索・ベクトル検索・PostgreSQL の GIN 索引を比べ、ファセットと更新の反映の遅れを測る。どちらも中身は Lucene。使い捨ての実験なので `day052/` の中に置く。

## 進め方

1=準備（3つを立てて入れる・分かち書き）、2=検索の比較、3=PostgreSQL の GIN 索引、4=ファセット・Kibana、5=文書を増やす・反映の遅れ、6=まとめ

```sh
(cd ../day051 && npm install)    # チャンクは day51 の chunk.mjs を使う
docker compose up -d --build     # Solr :8952・Elasticsearch :9252・Kibana :5652
node load.mjs                    # 同じチャンクを Solr と Elasticsearch に入れる
node step1-analyze.mjs           # 同じ文の分かち書きを比べる
node step2.mjs                   # day51 の 19 問と 50 語で Solr・ES・意味・意味＋BM25 を比べる
npm install && node step3.mjs    # PostgreSQL の GIN・PGroonga と比べる（Solr の chunks は 10 万本に置き換わる）
node step4.mjs                   # ファセット。GROUP BY・CTE・Solr の facet・ES の aggregation を比べる
node step4-kibana.mjs            # Kibana の Discover で ES|QL を動かして画面を撮る
```

## ステップ1 準備

Solr 9.11（Lucene 9.12.3）、Elasticsearch 9.2.0（Lucene 10.3.1）、Kibana 9.2.0。セキュリティは手元用に切った。

| | 予想 | 結果 |
|---|---|---|
| kuromoji | Solr は標準、ES はプラグイン | そのとおり。ES は `Dockerfile.es` で `analysis-kuromoji` を足す |
| メモリ（Solr） | 約 1GB | 224〜578MB |
| メモリ（ES） | 約 1.5GB | 1.46〜1.53GB（ヒープ 1GB） |
| メモリ（Kibana） | 約 700MB | 606〜888MB |
| 3つの同時起動 | ぎりぎり入る（3.2GB） | 合計 2.7GB で動く |
| 1,477 本の投入 | 2 秒以内 | Solr 450〜653ms、ES 349〜415ms |
| 索引の大きさ | 本文の 1〜2 倍 | Solr 975KB、ES 0.96MB（本文 876KB の 1.1 倍）。ES の内訳は本文の保存 622KB・転置 344KB |
| `パスワードのリセット` | 2語 | `パスワード` / `リセット` |
| `荒らしの判定` | `荒らし` / `判定` | `荒らす` / `判定`（原形にする） |
| `rows_affected` | `rows` / `affected` | そのとおり |

ベクトルの 2.2MB（1,477 本）より転置インデックスの 344KB のほうがずっと小さい。

- **分かち書きは Solr と ES で全部同じ**だった（10 文）。`走った` → `走る`、`東京都に行く` → `東京` / `都` / `行く`、`関西国際空港` → `関西` / `国際` / `空港`
- **辞書にない語は切り方がずれる**。`パスキー` は `パ` / `スキー`、`タイムライン` は `タイム` / `ライン` になる。このため `スキー` で探してもパスキーのチャンクが 9 本当たる
- Docker の VM のディスクが 92% で、ES は既定のしきい値（85%・90%）でシャードを置かず、状態が red になり Kibana が 503 を返した。実験用に `cluster.routing.allocation.disk.threshold_enabled=false` を付けた

## ステップ2 検索の比較

day51 の 19 問と 50 語を、人が語を選ばず、文のまま投げた。title・heading・body を同じ重みで探す（Solr は edismax、ES は multi_match）。RRF は意味と ES の上位 50 件ずつを、しきい値なしで混ぜた。

| | 言い換え | MRR | 固有名詞 | day33 | 稀な語 | 1回（p50） |
|---|---|---|---|---|---|---|
| Solr | 80% | 0.60 | 100% | 50% | 49/50 | 7.6ms |
| Elasticsearch | 80% | 0.61 | 100% | 50% | 49/50 | 7.4ms |
| 意味（day51 の A 相当） | 80% | 0.80 | 100% | 100% | 25/50 | 9.4ms |
| RRF（意味＋BM25） | 90% | 0.74 | 100% | 75% | 48/50 | 17.0ms |
| 参考: day51 の F（意味＋しきい値付き pg_trgm） | 80% | 0.80 | 100% | 75% | 50/50 | 約 110ms |
| 予想（Solr・ES） | 60% | 0.5 | 100% | 25〜50% | 95% | 2〜5ms |
| 予想（RRF） | 90% | 0.80 | | 100% | 48/50 | |

時間は HTTP の往復込み。

- **Solr と ES は同じ**。上位5件は 69 問中 67 問で順番まで一致。分かち書きと BM25 が同じなので、差はほとんど出ない
- **文のまま探しても語が拾えると強い**。kuromoji が語を切るので、人が語を選んだ ILIKE 回数順（80%・MRR 0.63）と同じ水準になった。pg_trgm の 50% より高い。順位は意味の 0.80 に届かない
- **語がないものは届かない**。`タイムライン`・`非推奨` は 0 位で、day33 が 50%
- **稀な語は語に切れても当たる**。`rows_affected` は `rows` と `affected` に切れるが、珍しい語は BM25 で重くなる。外したのは `http.Get` だけ（`http` と `get` はよくある語）
- **しきい値なしでも RRF は壊れなかった**。day51 の E（言い換え 70%・MRR 0.53）と違い、BM25 は語の合わない文書を返さない。意味が外した「DB の更新と通知」は 4 位に入った。「本番の例外」は BM25 が 1 位でも意味の上位 50 件になく、RRF では 1/61 しか取れず上位5件から落ちた

## ステップ3 PostgreSQL の索引

`groonga/pgroonga`（PostgreSQL 18.6・PGroonga 4.1.0）で、GIN + pg_trgm と PGroonga を比べた。PGroonga の既定は文字の 2 文字切り（TokenBigram）で、語で切る TokenMecab も試し、`&@*` の類似検索に文を渡した。

| 検索の質（1,477 本） | 言い換え | MRR | 固有名詞 | day33 |
|---|---|---|---|---|
| pg_trgm | 50% | 0.27 | 100% | 25% |
| PGroonga 2文字 | 30% | 0.25 | 100% | 0% |
| PGroonga MeCab | 60% | 0.45 | 100% | 0% |
| 参考: Solr・ES | 80% | 0.60 | 100% | 50% |

| 10 万行 | 語を探す1回（p50） | 索引 | 作る時間 |
|---|---|---|---|
| ILIKE 索引なし | 563ms | なし | なし |
| GIN + pg_trgm | 14.3ms | 85MB | 5.2 秒 |
| PGroonga 2文字 | 2.3ms | 139MB | 4.2 秒 |
| ES | 3.4ms | 20MB | 15.8 秒 |
| Solr | 2.8ms | 20.6MB | 34.1 秒 |

10 万行は 1,477 本を 68 回複製したもの。ES と Solr の 20MB は、同じ本文の圧縮が効いた値で、実際の 10 万本の大きさではない。PGroonga の索引は PostgreSQL の外のファイルなので `pg_relation_size` は 0 で、ディスクの `pgrn*`（`small_*` の 2 表の分も含む）で測った。ES と Solr は body だけ、ほかはタイトルと見出しも含めて探す。

- **速さは DB の索引で足りる**。ILIKE の 563ms が GIN で 14ms、PGroonga で 2.3ms。Solr・ES と同じ桁
- **検索の質は分かち書きと順位で決まる**。同じ PGroonga でも、語で切ると言い換えが 30% → 60%。文字で切る方法は語の境界が分からず、順位も弱い。kuromoji と BM25 の Solr・ES が一番高い
- **ヒット数は比べられない**。ILIKE・PGroonga はタイトルと見出しも含み、ES・Solr は body だけを探している（`パスキー` は 2,176 件と 612 件）

## ステップ4 ファセットと Kibana

語を探して day・source・version ごとの件数も出す1回の画面を、10 万本で比べた。語は 8 語の中央値。1回目と2回目を分けた。

| | 語あり 1回目 | 語あり 2回目 | 全件 1回目 | 全件 2回目 | 予想 |
|---|---|---|---|---|---|
| GROUP BY 3回 | 43.5ms | 41.1ms | 50ms | 46ms | 約 60ms |
| CTE で1回に | 18.3ms | 14.9ms | 66ms | 50ms | 約 25ms |
| Solr（facet） | 13.7ms | 4.6ms | 20ms | 6ms | 約 10ms |
| ES（terms aggregation） | 8.1ms | 5.7ms | 27ms | 9ms | 約 10ms |

全件の件数は 4 つとも readme 96,628・docs 3,808 で一致し、day の件数も Solr と ES で同じ。語ありの候補も 7 語は一致し、`ページ` だけ ILIKE が 10,268、kuromoji が 9,452（`ページング` などの一部の語は別の語になる）。

- **差は1回目より2回目に出る**。Solr と ES はキャッシュで 5ms ほどになるが、PostgreSQL の 2 回目はほとんど速くならない。文書の値は docValues から読むだけで済む
- **DB でも CTE で半分以下になる**。同じ検索を3回しないだけで 43.5ms → 18.3ms
- **Kibana は検索しない**。KQL の `body:検索` は、ES のスローログに `match` の `bool` クエリ（`size: 500`、強調表示つき）と `size: 0` の件数の2本として届いた。それぞれ 3ms ほど。ES|QL は `_query` API を使い、`FROM chunks | STATS ... BY day` の結果を棒グラフにする（[img/step4-kibana.png](img/step4-kibana.png)）。別名の日本語は構文エラーになる

## 全文検索の索引の中身

`_termvectors`（ES）・`/terms`・`luke`（Solr）で見た。body の項目で、語は 6,633 種類、文書 1,465、語の延べ 97,192 回（空の本文 12 本は数えない）。1,477 本の ES の索引 987KB の内訳は、本文の保存 622KB・転置 344KB・文書の長さ（norms）4.3KB・docValues 7.7KB。

| 語 | 文書数 | 延べ回数 |
|---|---|---|
| `1` | 893 | 2,176 |
| `id` | 222 | 395 |
| `ページ` | 139 | 237 |
| `nextcursor` | 10 | 14 |
| `items` | 8 | 8 |

`getTimeline` の body には 21 種類の語があり、`cursor` は 2 回（位置 6・32）、`ページ` は 5 回（位置 3・9・14・30・35）。位置を持つので、語の並びで探す（フレーズ検索）ことができる。`パスワード` は 66 文書、`パス` は 37 文書。
