# day52 全文検索（Solr・Elasticsearch・Kibana）

day51 で測れなかった、転置インデックスと BM25 の全文検索を試す。同じ 1,477 本と同じ問いで、Solr・Elasticsearch と、day51 の文字列の検索・ベクトル検索・PostgreSQL の GIN 索引を比べ、ファセットと更新の反映の遅れを測る。どちらも中身は Lucene。使い捨ての実験なので `day052/` の中に置く。

## 進め方

1=準備（3つを立てて入れる・分かち書き）、2=検索の比較、3=PostgreSQL の GIN 索引、4=ファセット・Kibana、5=文書を増やす・反映の遅れ、6=まとめ

```sh
(cd ../day051 && npm install)    # チャンクは day51 の chunk.mjs を使う
docker compose up -d --build     # Solr :8952・Elasticsearch :9252・Kibana :5652
node load.mjs                    # 同じチャンクを Solr と Elasticsearch に入れる
node step1-analyze.mjs           # 同じ文の分かち書きを比べる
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
