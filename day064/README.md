# day64: SPOF と冗長化

## ステータス

完了

SNS（[products/sns/](../products/sns/README.md)）の部品を1つずつ落とし、どこが単一障害点（SPOF）か、二重にすると何が残るか、機能を落として動き続けられるかを確かめる。day34（Go を2台）・day43（DB の昇格）の続き。実験のスクリプトは [lab/](lab/)。

## まとめ

```
1台      : 全滅の SPOF は edge・web・api・db の4つ（storage・mailpit は一部の機能だけ）
二重にする: web・api は台を足せば済む。残るのは入口（edge・lb）と状態を持つもの（db）、加わるのが redis
待ち      : 消えた台への「つなぐ待ち」で決まる。edge・lb とも 1 秒にした
固まった台: 能動的なチェックでも外すまで 3.5 秒、送った分は救えない
読むだけ  : 世代を覚えても、鍵とプロフィールが primary にあり止まる
遠くに置く: 時間 ≒ 往復の回数 × 遅れ。同期の相手は同じリージョンに
```

| 分かったこと | 数字 |
|---|---|
| edge のつなぐ待ちが既定（60秒）だと、web の片方を落とした時に詰まる | 3〜39 秒待つ → 1 秒にして失敗 0 件 |
| 作り置きが Go の 500 を覚え、戻った後もエラー | 278 秒 → 5xx を投げる形にして 0 秒（[postmortem.md](postmortem.md)） |
| HAProxy（1秒ごとに `/readyz`）でも、固まった台に送った分は失敗する | DOWN まで 3.5 秒、約66件（nginx の読む待ち5秒は約97件） |
| 世代を台のメモリに覚える（`TOKEN_GEN_TTL` 5s） | 世代を引く回数 600→12、ほかの台で止まるまで 0.3〜4.4 秒 |
| 同期の書き込み・DB を遠くに置いた時（往復 50ms） | 1件 53.6ms、タイムライン 112ms（TTL 5s で 60ms） |
| web と web2 が別のビルドだと、POST が 409 | 古い台に振られた POST が全部失敗 |

## 進め方

1=SPOF を数える（1台の構成）、2=層ごとに二重にする、3=能動的なヘルスチェック（HAProxy）、4=機能を落として動き続ける＋トークンの世代を覚え置く、5=どこまで広げるか（AZ・リージョンの遅れ）、6=ポストモーテムとまとめ。

```bash
cd products/sns && docker compose --profile web up -d --wait   # 既定の1台: db・api・storage・mailpit・web・edge
cd day064/lab && node setup.mjs && ./step1.sh                  # 部品を kill → check.mjs → up -d --wait → check.mjs を2回
source env2.sh && ./step2.sh                                   # ステップ2: web2・api2・lb・redis・replica を足した構成。kill の後 40 秒 check.mjs を繰り返す
sh step3/run.sh 1                                               # ステップ3: 検証用の LB（nginx-v1・haproxy-a・haproxy-b）× kill・pause × GET・POST
source step4/env4.sh && sh step4/c.sh                         # ステップ4: cookie のセッション・TOKEN_GEN_TTL・STALE で primary を落とす（ほか a.sh・b.sh・d.sh）
sh step5/run-sync.sh && sh step5/run-db.sh                    # ステップ5: 往復の遅れを足す中継（step5/delay）を挟んで、同期の書き込みと api → db を測る
```

## ステップ1: SPOF を数える（1台の構成）

edge（:8100）経由のブラウザ（Playwright、[lab/check.mjs](lab/check.mjs)）で6つの操作を流し、部品を `docker compose kill` で1つずつ落とした。2回の範囲（a は判定を直した後の2回）。落とさない時は全部通る（a 426・b 91・c 305・d 366・e 893・f 257 ms）。

| 落とす | a 未ログインのプロフィール | b タイムライン | c ログイン | d 投稿 | e 画像の投稿 | f リセット |
|---|---|---|---|---|---|---|
| edge | 拒否 | 拒否 | 拒否 | 拒否 | 拒否 | 拒否 |
| web | 502（約14秒） | 502（約14秒） | 502 | 502 | 502 | 502 |
| api | 「いま表示できません」 | 同じ | 「いま処理できません」 | 欄なし | 欄なし | 「いま処理できません」 |
| db | 「いま表示できません」 | 同じ | 「いま処理できません」 | 欄なし | 欄なし | 「いま処理できません」 |
| storage | 通る | 通る | 通る | 通る | `Failed to fetch` | 通る |
| mailpit | 通る | 通る | 通る | 通る | 通る | 受け付けは出るが届かない |

全滅は edge・web・api・db の4つ、一部だけ欠けるのは storage・mailpit の2つで、予想どおり。予想と違ったのは次の所。

- **エラーは速い**: api・db が落ちても、エラーの画面は 50〜300ms で出た（名前が引けず `no such host` ですぐ失敗する）。予想した「数秒待たされる」のは web を落とした時で、edge が消えた web につなぎに行き、502 まで約14秒かかった（day34 の lb と同じ。edge の `proxy_connect_timeout` は既定の 60 秒のまま）
- **作り置きは、温まっていれば落ちても見える**: 直前に開いた未ログインのプロフィールは、api を止めても db を止めても投稿ごと見えた。流れの中で a が失敗したのは、直前の投稿で札が消えて冷えていたため
- **作り置きが失敗を覚える**: `publicProfile`・`publicPosts`（`web/src/lib/public.ts`）は、Go の 500 を例外にせず `{status: 500}` として返すので、失敗が作り置きに入る。db を戻した後も a だけが「いま表示できません」のままで、戻るまで約277秒（`revalidate: 300`）。本人が投稿して札が消えれば、すぐ戻る
- **ログイン済みの画面は BFF で止まる**: db を落としている間、タイムラインでは Go にエラーが出ない。BFF が bff の DB でセッションを引く所で止まっている
- **戻した後**: api・web とも、手を加えずに db につなぎ直した
- **外の AI（判定）は、もう機能を落として動いている**: 手元の鍵が無効（401）で、投稿は `判定せずに載せます` で通った（day28 の fail-open）
- 落としたメールは捨てられ、送り直されない（api のログに `lookup mailpit … no such host`）

## ステップ2: 層ごとに二重にする

web・web2（edge が振る）、api・api2（lb が振る）、redis（回数のバケツ・知らせ・作り置き）、db-replica（social の読み取り）を足し（[lab/env2.sh](lab/env2.sh)）、部品を1つずつ kill して 40 秒の間 a〜f を繰り返した（[lab/step2.sh](lab/step2.sh)）。通った回数/流した回数（2回分）。

| 落とす | 予想 | a | b | c | d | e | f |
|---|---|---|---|---|---|---|---|
| web の片方（edge 1秒） | 全部通る | 5/5 | 5/5 | 5/5 | 5/5 | 5/5 | 4/5※ |
| api の片方 | 全部通る | 6/6 | 6/6 | 6/6 | 6/6 | 6/6 | 4/6※ |
| lb | 全滅 | 0/6 | 0/6 | 0/6 | 0/6 | 0/6 | 0/6 |
| redis | 通る・投稿が遅い | 6/6 | 6/6 | 6/6（+150〜250ms） | 6/6 | 6/6 | 6/6（+190ms） |
| db（primary） | 全滅 | 0/6 | 0/6 | 0/6 | 0/6 | 0/6 | 0/6 |
| db-replica | 全部通る | 6/6 | 6/6 | 6/6 | 6/6 | 6/6 | 6/6 |

※ 部品と関係なく、確かめ役の f がメールの上限（IP ごとに1分10通、Redis で共有）を使い切ったもの。

全滅の SPOF は edge・lb・db の3つが残り、予想どおり。予想と違ったのは次の所。

- **web の片方は、edge のつなぐ待ちしだい**: 既定（60秒）では、落ちた直後から（10秒を待たずに）消えた台へのつなぎで 3〜39 秒待ち、ブラウザの 15 秒で打ち切られる操作が出た（`connect() failed (113: Host is unreachable)`。ARP が引けない間は 14 秒前後、その後は約 3 秒）。edge に `proxy_connect_timeout 1s` を足すと（[edge/default.conf](https://github.com/mtkhash/poc-sandbox/blob/day64/products/sns/edge/default.conf)）失敗は 0 件、回し直された分が約 1 秒遅れるだけ。この設定は残した
- **redis で遅れたのは投稿でなくログインとリセット**: 回数のバケツのブレーカー（5秒）が切れるたびに、最初の1回が 200ms の時間切れを待つ（day34）。投稿は遅れなかった。作り置きの札は消せず（`札を消せませんでした … 100ms で時間切れ`）、web と web2 の間で古い画面が残りうる
- **db（primary）は replica があっても全滅**: social の読み取りは replica へ逃がしているが、BFF のセッション・利用者の表・トークンの世代が primary にある。db を戻した後は、ステップ1と同じく未ログインのプロフィールが作り置きの 500 のまま
- **db-replica は時間切れも出ず**: 名前が消えて `no such host` ですぐ失敗し、primary で読んだ
- **web と web2 のイメージが違うと、POST が 409**: compose の web2 は web と別にビルドされ、古い web と新しい web2 が混ざると Server Action の ID が合わず `Failed to find Server Action`。edge が古い方に振ったログイン・投稿は全部失敗した。同じイメージにすると直った。台を増やすと「同じ版が揃っているか」が新しい失敗の元になる

## ステップ3: 能動的なヘルスチェック（HAProxy）

api・api2 の前に検証用の LB を立て、day34 ステップ5 と同じ負荷（毎秒40件を25秒、5秒目に api2 を止める。[lab/step3/fo.mjs](lab/step3/fo.mjs)）で失敗（200/401 以外）を数えた。HAProxy 3.4.8 は `option httpchk GET /readyz`・`inter 1s fall 2 rise 2`・`timeout check 1s`・`timeout connect 1s`・`timeout server 20s`・`retries 1`・`option redispatch`（[haproxy-a.cfg](lab/step3/haproxy-a.cfg)）、b はそれに `on-marked-down shutdown-sessions`。2回の値。

| 止め方・種類 | 予想（HAProxy） | nginx-v1（つなぐ 1s・読む 5s） | haproxy-a | haproxy-b |
|---|---|---|---|---|
| kill GET | 0 | 0／0 | 0／0 | 20／21 |
| kill POST | 0〜2 | 1／0 | 0／1 | 22／23 |
| pause GET（客5秒） | 約50 | 105／96 | 66／66 | 66／66 |
| pause POST（客5秒） | 約50 | 97／93 | 67／66 | 67／67 |
| pause GET（客12秒） | — | **0／0**（最大 5.03 秒） | 66／66 | 66／66 |
| pause POST（客12秒） | — | 97／97（504） | 67／67 | 67／66 |

- **外すまで 3.5 秒**: 止めてから DOWN まで、どの回も 3.48〜3.53 秒。1秒間隔 × 2回に、各回の時間切れ 1 秒が足される（予想の 2〜3 秒より長い）。戻すと pause は 1.1〜1.9 秒、kill は起動を含めて 2.9〜3.8 秒で UP。消えた IP を拾い直すには `resolvers`（127.0.0.11）が要った
- **固まった台に送った分は救えない**: pause の失敗は、DOWN の前に api2 に振られた件数（60〜68件）とほぼ同じ。DOWN にしても送った分は `timeout server`（20秒）まで待ち続ける（`66 sessions active, 0 requeued`）。予想より多いのは、外すまでが 3.5 秒だったため
- **shutdown-sessions は数を変えず、速さだけ変える**: pause の失敗が返るまでが、客の待ち（5秒・12秒）から DOWN の時点（p50 約1.7秒・最大3.5秒）になる。代わりに kill では、送り直しを待っていた接続まで DOWN の時に切り、20〜23件が失敗した
- **読む待ちを縮めた nginx は、GET なら待てる客に 0 件**: 5 秒待って次の台に送り直す。HAProxy は既定ではつなぐ時の失敗しか送り直さない（`retry-on` を付けていない）。POST はどちらも送り直さない
- **決めたこと**: SNS の lb は nginx のままにする。能動的なチェックが効くのは「外した後に来る分」で、固まった台に送った分は、どの道具でも読む待ちか客の諦めまで失敗する。固まった台を早く外すより、固まらせない（day58 の時間切れ・day57 の札で絞る）・GET は短い読む待ちで送り直す、の方が効く

## ステップ4: 機能を落として動き続ける

primary が落ちても読むだけは生かせるかを見るため、primary を引く所を3つ外した。

- **セッション**: BFF を `BFF_SESSION_STORE=cookie` にする（day25 の口）
- **トークンの世代**: Go の台のメモリに覚える（[api/gencache.go](https://github.com/mtkhash/poc-sandbox/blob/day64/products/sns/api/gencache.go)）。`TOKEN_GEN_TTL` の間は DB を引かない。`TOKEN_GEN_STALE` の間は、DB に聞けない時に GET・HEAD だけ最後の世代で判定する。この台で世代を進めた時（リセット・2段目・Back-Channel Logout・退会が 2xx）は覚えを捨てる。既定はどちらも 0（今までどおり毎回 DB）
- **作り置き**: `publicProfile`・`publicPosts` は、Go の 5xx を値で返さず投げ、作り置きに入れない（[web/src/lib/public.ts](https://github.com/mtkhash/poc-sandbox/blob/day64/products/sns/web/src/lib/public.ts)）

| 測ったこと | 予想 | 結果 |
|---|---|---|
| 世代を引いた回数（同じ人の GET を毎秒20件・30秒・2台） | 約98%減る | TTL 0 で 600 回 → 5s で 12 回（2台 × 30秒 ÷ 5秒） |
| 世代を進めてから古いトークンが断られるまで（5回） | 台ごとに 0〜5 秒 | 受けた台は 18〜92ms（覚えを捨てる）、もう1台は 0.3〜4.4 秒 |
| primary を落とした時のタイムライン（STALE 5m） | 通る | **ほぼ通らない**（1/3・0/3）。世代は覚えで通る（13件）が、その先で止まる |
| db を戻してから、冷えたプロフィールが見えるまで | 1秒未満 | 0 秒（直す前の版は 278 秒） |
| 温めたプロフィールは落ちている間も見えるか | 見える | 直す前・後とも 20 秒の間ずっと見えた |

世代を外しても、タイムラインは primary の別の所で止まった。

- **鍵**: 投稿者の名前を復号する利用者ごとの鍵（day60 の `keys` の DB）を、replica で読む時も primary から引く
- **ブレーカーの数え違い**: 鍵の失敗を「replica の失敗」と数え、ブレーカーを開いて primary で読み直し、500 になる（`reads_health.go`）
- **プロフィール**: `Profile` は replica に逃がす先に入っておらず、social の primary で読む（a が通らない理由）
- **SSE と裏の仕事**: `/events` と、裏の仕事（使用済みの値の掃除など）も primary を引き、落ちている間ずっとエラーを出す

読むだけを生かすには、読む道にある依存（鍵・プロフィール）を全部 replica か覚えに寄せる必要がある。1つずつ外しても、次の primary が見つかる。STALE は障害の間、止めたトークンでも読み取りに通すので、既定は 0 のままにした。

## ステップ5: どこまで広げるか

AZ 間（往復 1ms）・リージョン間（50ms）を、往復の遅れを足す TCP の中継（[lab/step5/delay/main.go](lab/step5/delay/main.go)）で作った。Docker Desktop のカーネルでは `tc qdisc … netem` が `Operation not supported` だった。実際に足された往復は約 +0.1・+1.2・+51.5ms。

PostgreSQL 17 の primary と同期の standby（`synchronous_commit=on`）の間に挟んだ。2回の値。

| 往復 | 予想（1件） | 1件 p50 | 1本の件/秒 | 8本の件/秒 |
|---|---|---|---|---|
| 0 | 0.5ms | 0.67〜0.69ms | 1208〜1426 | 4604〜5138 |
| 1ms | 1.5ms | 1.68〜1.69ms | 558〜580 | 2964〜3038 |
| 50ms | 51ms | 53.5〜53.6ms | 18〜19 | 146〜147 |
| 50ms・`local` | — | 0.65ms | 1467〜1469 | 6178〜6681 |

SNS の api → db（account・social・keys・ledger）に挟み、`GET /timeline`・`GET /users/{name}/posts` を50回（p50）。

| 往復 | TTL 0: timeline | TTL 0: posts | TTL 5s: timeline | TTL 5s: posts |
|---|---|---|---|---|
| なし | 2.1〜2.5ms | 1.6〜2.1ms | 1.7〜1.8ms | 1.4〜1.6ms |
| 1ms | 4.1〜4.4ms | 4.9〜5.2ms | 2.8〜3.5ms | 3.7〜4.4ms |
| 50ms | 112ms | 162ms | 60ms | 110ms |

- **時間 ≒ 往復の回数 × 遅れ**: 同期の書き込みは1件に往復1回で、遅れがそのまま足される。8本にすると、まとめて書くので 50ms でも1本の約8倍（予想どおり）
- **タイムラインの問い合わせは2回**（予想は約4回）: 世代と、タイムラインの1本（複数の表を1つの文で引く）。投稿の一覧は3回（世代・見える範囲の確かめ・一覧）。鍵は覚え（`DATA_KEY_CACHE`）で0回。世代を覚える（TTL 5s）と1回減り、50ms では 112→60ms
- **非同期（`local`）は 50ms でも 0 の時と同じ速さ**。代わりに、落ちた時に standby に届いていない分が消える（day43）
- **決めたこと（線引き）**: 同期の相手と、api から引く DB は同じリージョン（往復 1ms 以内）に置く。リージョンをまたぐのは非同期の replica だけにし、消えうる分は冪等なやり直し（day42）で補う。台数は、1台 → 同期の相手で2台 → リージョンごとにその組（費用も台数に比例して倍になる）

## ステップ6: ポストモーテム

ステップ1の「DB を戻した後も、未ログインのプロフィールが約5分エラーのまま」を [postmortem.md](postmortem.md) に書いた（要約・影響・時系列・原因・効いたこと・次の手）。時系列を書くと、いちばん大きな穴は検知だった。戻った後は Go にリクエストが来ないので、Go のエラー率では正常に見える。次の手に、画面の側から外形で見る監視を置いた（未着手）。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| SPOF を数える（どこが落ちると全滅か） | 1台では edge・web・api・db の4つ。二重にしても edge・lb・db の3つが残る |
| 層ごとの冗長化 | web・api は台を足すだけ。ただし LB のつなぐ待ち（1秒）と、台の版を揃えることが要る。LB 自身（keepalived・マネージド LB）は手元では試していない |
| 機能を落として動き続ける | redis は落ちても全部通る（ログインが +150〜250ms）。primary が落ちると、世代を覚えても鍵とプロフィールで止まる。作り置きは温まっていれば落ちても見える |
| どこまで広げるか | 時間 ≒ 往復の回数 × 遅れ。50ms で同期の書き込み 1件 53.6ms。同期は同じリージョンの中、リージョンをまたぐのは非同期 |
| 能動的なヘルスチェック（HAProxy・Envoy） | HAProxy で DOWN まで 3.5 秒、固まった台に送った分は救えず、SNS は nginx のまま。Envoy は試していない |
| トークンの世代の覚え置き | `TOKEN_GEN_TTL`・`TOKEN_GEN_STALE` を足した（既定 0）。受けた台は覚えを捨てて即時、ほかの台は最大 TTL ずれる |
| 壊した時の記録をポストモーテムの形で書く | [postmortem.md](postmortem.md) |

## 後片付け

検証用の LB（lbtest）・同期の実験（lab64）・遅れの中継・`pg_stat_statements` を消し、`log_min_duration_statement` を戻した。web2・api2・lb・redis・db-replica も消し、SNS は既定の1台の構成に戻した。確かめに作った利用者（spof64*）は手元の DB に残っている。`lab/logs2`〜`logs4`（区間ごとのコンテナのログ）はコミットしない。
