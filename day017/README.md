# day17: LEMP（Linux + nginx + MySQL + PHP-FPM）の掲示板

Webスタックの変遷の3つ目（2000年代後半〜）。day16のLAMPと同じ掲示板（`bbs.php`）を、アプリのコードは変えずに、**Apache + mod_php（PHPがWebサーバーの中）→ nginx + PHP-FPM（WebサーバーとPHPの実行を分離）**に替えて、何が速くなり・設定し直しになり・新しい落とし穴になるかを見る。

## ステータス

完了（2026-10-15）

## 位置づけ

- アプリ（`bbs.php`・`db.php`・MySQLのスキーマ・`bbs_app`ユーザー）はday16そのまま。替えるのはWebサーバーと実行方式だけ
- nginxはPHPを実行せず、`.php`をFastCGIでPHP-FPMに渡す。`.htaccess`は読まないので、day16の守りはnginx設定に書き直す
- day16の数値（静的3.6ms・mod_php掲示板4.4ms・CGI29.9ms・Go2.1ms）と比べる。Apache + PHP-FPMも並べて「nginxのおかげ/PHPを分けたおかげ」を切り分ける
- Docker Composeで手元だけ（`127.0.0.1`）。ポートは nginx 8083・MySQL 3308（day16と重ならないように）

## 進め方

14ステップ。1=準備、2=プロセスの形、3=FastCGI、4=.htaccessの書き直し、5=遅いクライアント、6=502/504とslowlog、7=プール分割、8=ロードバランスとセッション、9=キャッシュ、10=速さ、11=無停止入れ替え、12=WordPress、13=aptで1台に積む、14=まとめ。

## ステップ1: 準備（nginxとPHP-FPMを分けて動かす）

3コンテナ（`web`=nginx 1.30 / `php`=php:8.5-fpm / `db`=mysql:9.7）。day16の`public/`・`db/init/`をコピーし、`http://localhost:8083/bbs.php`で開く。投稿・削除・CSRFの403がday16と同じに動いた（コードは未変更）。

- **nginx→PHPは3行**: `fastcgi_pass php:9000`・`fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name`・`include fastcgi_params`。渡す環境変数は day15 の `env.cgi` と同じ名前が並ぶ
- **PHPから見るとFPM**: `phpinfo()`のServer APIが`FPM/FastCGI`。`$_SERVER`には、nginxが渡した値（`SERVER_SOFTWARE=nginx`・`REMOTE_ADDR`=接続元）とFPMコンテナ自身の値（`HOSTNAME`・環境変数）が混ざる
- **静的ファイルはPHP-FPMに届かない**: `static.txt`はnginxのログだけ、`.php`は両方のログに残る。day16のApacheはPHP入りの子（1つ約17MB）が静的も返していた
- **両コンテナに`public/`が要る**: php側から外すと`.php`が404（`File not found.`）、nginx側から外すと`.php`は動く＝nginxは`.php`の実在を確かめずパスだけ渡す（ステップ4のpathinfoの下地）
- **環境変数と`clear_env`**: FPMの既定は子に環境変数を渡さない（`clear_env=yes`）が、公式イメージは`no`。**FPMでは渡した環境変数が`$_SERVER`にも入る**（mod_phpは`getenv()`のみ）。`$_SERVER`を丸ごと出すデバッグ画面を本番に残すとDBパスワードが漏れる

## ステップ2: プロセスの形（nginxのイベントループと、PHP-FPMのプール）

| | 親 | 子 | 1つ | 子が同時に持つもの |
|---|---|---|---|---|
| nginx | master(root) | worker 8（CPU数） | 約2.8MB | 多くの接続（既定1024） |
| PHP-FPM | master(root) | 子2〜5（www-data） | 約10〜14MB | 1リクエスト |
| （day16）Apache prefork | 親(root) | 子5〜150 | 約17MB | 1接続 |

nginxのworkerとFPMの子は別コンテナの別プロセスで親子ではない。公式FPMは`pm=dynamic`・`max_children=5`（day16の`MaxRequestWorkers 150`よりずっと少ない）。

- **1秒のページ20件同時**: FPM(子2から)約5.7秒／FPM(static5)4.1秒／Apache約3.9秒。PHPだけ見るとnginxでも速くならない（子の上限がそのまま同時処理数）
- **負荷中のほかのリクエスト**: Apacheは静的も2.7秒待たされる（同じ子の列）／nginxは静的0.005秒・PHPは3.8秒待ち。nginxは静的を自分で返すので詰まりに巻き込まれない
- **nginxのworkerは1スレッドで多接続**: worker1・接続16に絞ると、何もしない接続は閉じて再利用（`reusing connections`）、PHP詰めだと1件2本（ブラウザ＋FPM）で7件が限度。既定（8×1024）では2000本を合計1MB・4msで持てた

## ステップ3: FastCGIを覗く

`cgi-fcgi`でnginxを通さず9000番に直接頼み、FastCGIがCGIと同じ「環境変数＋本文を渡し出力を受け取る」形で、違いは常駐してソケット越しに何度も頼めることだと確かめた。

- **`SCRIPT_FILENAME`は頼む側が決める**: 9000番に直接つなげば、ドキュメントルート外の`/opt/secret/admin.php`も実行でき、`DB_PASSWORD`まで返った。**だから9000番は公開しない**（レンタルサーバー/クラウドでFPMポートを晒すと侵入口）
- **拡張子の縛り**: 画像偽装PHP（`cat.jpg`）を直接頼んでも`security.limit_extensions=.php .phar`で403。`cgi.fix_pathinfo`も今は既定`false`
- **Unixソケット**: 権限（`0660`だとnginx(`nginx`ユーザー)がつなげず502、`0666`で通る）。速さは最小`hello.php`で約4,200→約5,000 req/s（TCPより約2割速い。ループバックでもTCPはカーネルのネットワーク処理を通るため）。ただしDB込みでは埋もれる。TCPは別マシンにも渡せる利点（ステップ8へ）

## ステップ4: `.htaccess` からの書き直し

day16の`uploads/.htaccess`はコピーしてあるが**nginxは読まない**ので、`/uploads/shell.php`が実行されWebシェルが復活した。nginx設定（`nginx/default.conf`）に書き直す。

- **`location`の優先順位の落とし穴**: 素の`location /uploads/ { deny all; }`だと、正規表現の`\.php$`が勝ち、**守りたい`.php`は通り、画像だけ403**という逆の結果。`.php`を止める正規表現（`~ ^/uploads/.*\.php$`）を、一般の`\.php$`より前に置く
- **`try_files $uri =404`**: `.php`のlocationに足すと、実在するファイルのときだけFPMへ渡す。`/uploads/cat.jpg/x.php`は届かない。当時の設定（`fix_pathinfo=1`＋`limit_extensions`空）を再現すると`cat.jpg`が実行された＝今の既定2つ＋`try_files`で多重に止める
- **きれいなURL**: `mod_rewrite`の`RewriteCond !-f`は`try_files $uri $uri/ /index.php?$args`に対応。`/posts/3`が`index.php`に回った
- 設定変更は`nginx -t`＋`nginx -s reload`が要る（`.htaccess`は毎リクエスト読まれていた）

## ステップ5: 同時接続と遅いクライアント（LEMPが広まった理由）

未完成のHTTPヘッダーを送り続ける遅い接続（slowloris風）を20本保持し、通常リクエストを測った。

| | 遅い20本の間 | 通常リクエスト |
|---|---|---|
| Apache prefork（子上限10） | 子が9〜10まで埋まる | 1本目が**10秒でタイムアウト** |
| nginx | worker8・FPMの子2のまま | 全部3〜6ms |

- Apacheは「1接続＝子1つ」なので、何もしない接続でも子を占める。nginxは接続を安く持ち、**リクエストが完成するまでFPMに渡さない**ので、PHPの枠は遅い接続に食われない
- 対策はどちらにもある（Apache `mod_reqtimeout` 既定20〜40秒・nginx `client_header_timeout` 既定60秒）が、**切るまで占める単位が「重いプロセス」か「軽い接続」か**で耐える本数が桁違い
- 本文もnginxが全部受けてからFPMに渡す（バッファリング）ので、遅いアップロードでも子は待たされない。2000年代後半の「開いているだけ・遅い」接続の増加が、preforkの頭打ちとnginx普及の背景

## ステップ6: 詰まった時（502・504とslowlog）

| 状況 | nginxから見ると | 返る |
|---|---|---|
| PHPの返事が遅い（読み取り3秒超） | つないだが返事なし | **504**（`upstream timed out`） |
| 待ち受けに誰もいない（閉じたポート） | つなげない（接続拒否） | **502**（`connect() failed (111)`） |
| ホストごと落ちている | 拒否も返らず無応答 | **504**（接続タイムアウト） |

**502=つなげない、504=遅い/居ない**。利用者にはどちらもエラーページで、切り分けはログだけ。状態ページ（`pm.status_path`）の`listen queue`・`max children reached`と、slowlog（2秒超のスクリプトを記録。MySQLのスロークエリログのPHP版）で、子の不足や遅い処理に気づける。

## ステップ7: プールを分ける（1台に複数のアプリ）

2プール（`www`=掲示板／`appb`=別アプリ・別ユーザー・メモリ32M・`open_basedir`）。

| | 分けられる | 確かめたこと |
|---|---|---|
| ユーザー・ファイル範囲・1リクエストのメモリ上限・子の枠 | ○ | `www`を詰めても`appB`は0.02秒で応答。appBは外のファイルを読めず、50MB確保で停止（mainは成功） |
| CPU・ホスト全体のRAM | **×** | 1コアに絞ると、mainの計算が単独2.05秒→appB同時で4.17秒 |

プールが分けるのは**処理枠・権限・1リクエストのメモリ上限**。CPU・RAM総量を仕切るのは**コンテナ(cgroups)**の仕事（`cpus`で絞った）。IISのアプリケーションプールと同じ狙い（1つが落ちても他に波及させない）。

## ステップ8: PHPを2台にして振り分ける（ロードバランスとセッション）

FPMを`php`・`php2`の2台にし、nginxの`upstream`でラウンドロビン（20回で10/10）。

- **day16の「セッションは2台で共有できない」が再現**: セッションは各台の`/tmp`にあり、フォームを表示した台と投稿を受けた台が違うとCSRFが合わず**毎回403**
- **直し方1: `ip_hash`**（同じ人を同じ台へ）→投稿が通る。偏る・その台が落ちると消える弱点
- **直し方2: Redisにセッションを外出し**（本筋）→ラウンドロビンのまま通り、同じトークンが両台で有効。「状態をプロセスの外に出す」。アップロードも同様に共有ストレージへ
- 台が落ちても生存台に振る（`max_fails=1 fail_timeout=10s`）

## ステップ9: nginxでキャッシュする（速くなる・漏れる）

`fastcgi_cache`で重い一覧（DB＋100ms）が **31→2007 req/s（約65倍）**。HITの間は「生成時刻」が止まる＝PHPを呼ばない。

- **掲示板は既定でキャッシュされない**: `session_start()`が`Set-Cookie`を返すため、nginxは`Set-Cookie`付きの応答をキャッシュしない（安全装置）
- **安全装置を外すと漏れる**: `Set-Cookie`を無視させると、**BがAのセッションID・CSRFトークンを受け取る**。これは攻撃ではなく、サーバーの設定ミスで1人分の応答を全員に配った＝セッションの漏れ（結果として他人になりすませる）
- **正しくは**: `Set-Cookie`は無視しない＋Cookie持ち・POSTは`fastcgi_cache_bypass`/`fastcgi_no_cache`で素通し。「全員同じでよいページだけキャッシュ」

## ステップ10: 速さ

同じ`ab -n 2000 -c 10`で掲示板を測った。

| | nginx+FPM | Apache(event)+FPM | Apache+mod_php |
|---|---|---|---|
| 最小PHP | 2.3ms | 2.6ms | 2.5ms |
| 掲示板（DB込み） | 4.8〜5.4ms | 4.6〜4.8ms | 4.7〜5.1ms |

- **per-requestはWebサーバーで変わらない**。3構成とも誤差範囲。決めるのはPHP実行＋DB往復（約5msのうち最小PHP2.3msを引いた差がDB分）。CGIだけ29.9msなのはプロセス起動分（FastCGIの常駐で消えた）
- nginxの意味は速さでなく、**同時接続・遅いクライアント耐性（ステップ5）と静的配信（ステップ2）**。`ab -c 10`では差が出ない
- OPcacheはFPMでも有効（共有メモリ8.8MB）。`pm.max_children`が同時DB接続の上限を決める（day16のmax_connections頭打ちの設計）

## ステップ11: 止めずに入れ替える（デプロイ）

処理中（6秒）のリクエストの最中に設定をv1→v2にして`reload`:

- **処理中は切られず最後まで返る**（6秒後に200・v1のまま。古いworkerが`is shutting down`で生き残る）
- **新規は新しいworkerで新設定（v2）**。どちらも落とさない（graceful。IISのオーバーラップリサイクルと同じ）。FPMも`USR2`で同様
- **OPcache `validate_timestamps=0`（本番向け・速い）の落とし穴**: ファイルを替えても古いコードが返り続け、`opcache_reset()`かFPMの`reload`が要る。シンボリックリンク切り替えデプロイでは`realpath_cache`が古いフォルダを指すので`$realpath_root`で渡す。share-nothingのPHPで気をつけるのは状態でなく**コードのキャッシュ**

## ステップ12: WordPressを載せる

`wordpress:php8.4-fpm`をnginxの後ろに置き、MySQLにWP用DBを作ってインストール（記録は`wordpress/`）。

- **パーマリンク（きれいなURL）が404**: WPはApache用に`.htaccess`を自動で書くが、nginxは読まない。`?p=1`の旧URLは動く
- **`try_files $uri $uri/ /index.php?$args`の1行で直る**（記事名ページが200に）。`.htaccess`頼みのプラグインも同じく書き直しが要る
- **`wp-login.php`への総当たりを`limit_req`で絞る**（`rate=5r/m burst=2`、10連打で4回目から503）

## ステップ13: Linuxに積み上げる（day16との差だけ）

systemd入りUbuntuに`apt`で`nginx php-fpm php-mysql mariadb-server`（`linux/Dockerfile`）。

| | day16 LAMP | day17 LEMP |
|---|---|---|
| PHPの動き方 | Apacheに組み込み | **独立サービス**`php8.5-fpm`（3サービスがactive） |
| つなぎ先 | （Apache内部） | **Unixソケット**`/run/php/php8.5-fpm.sock` |
| php.ini | apache2/・cli/ | **fpm/・cli/** |
| サイト有効化 | `a2ensite` | 手で**シンボリックリンク** |

- Ubuntuには`snippets/fastcgi-php.conf`があり、ステップ3・4で手で書いた設定が`include`1行で揃う（pathinfo処理込み）
- `php-fpm`メタパッケージは最小限で、`php-mbstring`が無く500→足す必要（イメージに入っている公式版との違い）
- 接続先は`pool.d/www.conf`の`env[...]`に書く（`clear_env=no`）。DBは`localhost`、ユーザーは`'bbs_app'@'localhost'`。イメージ545MB（day16 LAMPは558MB）

## ステップ14: まとめ

### CGI → LAMP → LEMP

| | day15 CGI | day16 LAMP | day17 LEMP |
|---|---|---|---|
| PHPの居場所 | 毎回起動 | Apacheの中 | **独立プロセス(FPM)** |
| Webとアプリ | 一体 | 一体 | **分離** |
| 掲示板の速さ | 29.9ms | 4.7〜5.1ms | 4.6〜5.4ms |
| `.htaccess` | — | 効く | **効かない** |

### LEMPで楽になったもの・新しい落とし穴

| | 楽になった | 新しい落とし穴 |
|---|---|---|
| 同時接続・遅い客 | イベントループで安くさばく | — |
| 静的ファイル | PHPの枠を使わず返す | — |
| スケール | FPMを別マシンにでき、ロードバランス | **セッション・ファイルが2台で共有できない**→外に出す |
| 設定 | 役割が分かれ見通しがよい | **`.htaccess`の守りが黙って外れる**・`location`の優先順位 |
| 速さ | キャッシュで桁違い | **Set-Cookieページを誤キャッシュでセッションが漏れる** |
| 入れ替え | graceful reloadで無停止 | **OPcache`validate_timestamps=0`で古いコードが残る** |

per-requestの速さはWebサーバーで決まらず、PHP実行＋DB往復で決まる。nginxの価値は同時接続・遅い客への強さと静的配信。

**今もApacheが残る**: `.htaccess`でレンタルサーバーに向く・WordPressなどの資産・小中規模ならmod_phpで十分。**nginxが増えた**: 常時接続/モバイルで「遅い接続」が増え、preforkが頭打ちになり、イベントループが合った。

**次の時代へ**: 「アプリを独立した常駐プロセスにし、Webサーバーを前段に置く」形は、次のMVCフレームワーク（Rails・Django・Laravel）やGo・Node.jsでも共通。day17の「nginx=前段の振り分け／FPM=アプリの実行」の分業が、以降のスタックの土台になる。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| nginx+FPMはmod_phpと比べ1リクエストの速さは変わるか | ほぼ同じ（約5ms）。差は同時接続・遅いクライアントで出る（5・10） |
| 速いとしてnginxのおかげかPHPを分けたおかげか | どちらでもない。Apache+FPMも同じ。per-requestはPHP実行＋DB往復（10） |
| 遅いクライアントが多い時、preforkとnginxの違い | Apacheは子が埋まり10秒タイムアウト、nginxは数msのまま（遅い接続はFPMに届かない。5） |
| FastCGIはCGIと何が同じ/違うか | 同＝環境変数と本文の受け渡し。違＝常駐しソケット越しに何度も頼める（3） |
| `.htaccess`が無くなると守りはどこで外れ、どう書き直すか | uploadsのPHP停止が外れWebシェル復活。`location`の順＋`try_files`で直す（4） |
| 子が全部埋まった時、利用者/運用者に何が見えるか | 遅いと504・つなげないと502。状態ページとslowlogで気づく（6） |
| プールで同居アプリをどこまで分けられるか | 処理枠・権限・メモリ上限は分離、CPU/RAM総量はコンテナの仕事（7） |
| 2台にすると何が壊れ、どう直すか | セッションが毎回403。ip_hashかRedisへ外出し。アップロードも共有へ（8） |
| キャッシュはどれだけ速く、何を漏らすか | 約65倍。Set-Cookieページ誤キャッシュで他人にセッションが配られる。Cookie/POSTはbypass（9） |
| 流したまま入れ替えると失敗は出るか。OPcache高速設定で何が起きるか | reloadは無停止。`validate_timestamps=0`で古いコードが残りreset/reloadが要る（11） |
| `.htaccess`前提のWordPressをnginxに載せるには | パーマリンクが404→`try_files`の1行。総当たりは`limit_req`（12） |

## 後片付け

- 手元のCompose（`day17`）は`docker compose stop`で止めた（ボリュームは残す。消すなら`down -v`）。day16も止めた
- 実験で使った別構成（ロードバランス2台・Redis・キャッシュ・Apache+FPM・1台積み上げ・WordPress）は確認後すべて撤去（コンテナ・ボリューム・WP用DB/ユーザー）
- 記録として残す: `public/`の実験ページ（`info.php`・`env.php`・`envcheck.php`・`host.php`・`hello.php`・`list_slow.php`・`whoami.php`・`static.html`・`appB/`）、`nginx/default.conf`（ステップ4の守り入り）、`linux/Dockerfile`（ステップ13）、`wordpress/`（ステップ12）
