# day17: LEMP（Linux + nginx + MySQL + PHP-FPM）の掲示板

Webスタックの変遷の3つ目（2000年代後半〜）。day16のLAMPと同じ掲示板（`bbs.php`）を、Webサーバーとの組み合わせだけ替えて動かす。**Apache + mod_php（PHPがWebサーバーのプロセスの中）** を、**nginx + PHP-FPM（Webサーバーと、PHPを実行するプロセスを分ける）** にする。アプリのコードとMySQLはそのままにして、Webサーバーと実行のしかたを替えると、何が速くなり、何が設定し直しになり、何が新しい落とし穴になるかを見る。

## ステータス

完了（2026-10-15）

## 位置づけ

- **アプリは day16 の掲示板をそのまま使う**（`bbs.php`・`db.php`・MySQLのスキーマ・アプリ用ユーザー）。変えるのはWebサーバーとPHPの動かし方だけにして、違いがアプリの書き方ではなく、スタックから来ていることが分かるようにする
- **nginxはPHPを実行しない**。`.php` のリクエストを FastCGI でPHP-FPMに渡し、返ってきた結果をブラウザに返すだけ。FastCGIは、day15のCGI（リクエストごとにプロセスを起動）を「プロセスを常駐させたまま、ソケット越しに何度も頼む」形にしたもの。day15・day16とのつながりとして見る
- **`.htaccess` はない**。day16で `.htaccess` に書いた守り（アップロード先でPHPを止める）やきれいなURL（`mod_rewrite`）を、nginxの設定に書き直す。書き直すのを忘れると、守りが黙って外れる
- **day16の数字とそのまま比べる**: `ab` の結果（静的ファイル 3.6 ms・mod_php の掲示板 4.4 ms・CGI 29.9 ms・Go 2.1 ms）と、preforkの子の数とメモリ、`max_connections` の頭打ち
- **Apache + PHP-FPM も比べる**: 「nginxが速い」のか「PHPを別プロセスにしたのが効いた」のかを分けるため、Apacheを event MPM + `proxy_fcgi` にしてPHP-FPMにつなぐ形も試す（今のApacheはこの形もとれる）
- Docker Composeで手元だけ（`127.0.0.1`）。ポートは day16（8081・8082・3307）と重ならないように、nginx を `8083`、MySQL を `3308` にする。1台のLinuxに `apt` で積み上げる形は、day16のステップ12と違う所だけを短く見る
- **WordPressはステップ9で載せるだけ**にする。パーマリンク（`.htaccess` の `mod_rewrite` 頼み）をnginxの `try_files` に書き直すところが、LEMPならではの見どころなので。WordPressの運用（プラグイン・更新・バックアップ）は、アイデアメモの「ブログ・メディア運営」に残す
- 各ステップに、コードリーディング・設定値の解説（「読むもの」）を入れ、問いを考えてから実験で確かめる（day16と同じ進め方）

## 進め方（案）

14のステップに分ける。区切りのよいところ（ステップ5の後・ステップ9の後など）で日をまたいでよい。

1. **準備（nginxとPHP-FPMを分けて動かす）**: Composeを `web`（公式の `nginx`）・`php`（公式の `php:*-fpm`）・`db`（day16と同じ `mysql`）の3つにする。day16の `public/` と `db/init/` をコピーして、掲示板が同じように動くことを確かめる。nginxとPHP-FPMの**両方のコンテナに、同じ `public/` をマウントする**必要がある理由（nginxは静的ファイルを自分で返し、PHP-FPMはファイルのパスを受け取って自分で読む）を確かめる。`phpinfo()` の Server API が `FPM/FastCGI` になり、`$_SERVER` の中身（`SCRIPT_FILENAME`・`REMOTE_ADDR`）がnginxから渡されたものになることも見る
   - 読むもの: nginxの設定（`server`・`location`・`root`・`index`、`location ~ \.php$` の中の `fastcgi_pass php:9000`・`fastcgi_param SCRIPT_FILENAME`・`include fastcgi_params`）、`fastcgi_params` の中身（day15の `env.cgi` で見た環境変数と同じ名前が並ぶ）、PHP-FPMの設定ファイルの置き場所（`php-fpm.conf` と プールの設定 `www.conf`）、`listen = 9000`
2. **プロセスの形（nginxのイベントループと、PHP-FPMのプール）**: `ps` でプロセスの木を見る。nginxは親（root）＋少数のworker（`worker_processes auto` でCPUの数）で、1つのworkerが多くの接続をイベントループで同時に持つ。PHP-FPMは親（master）＋子のプールで、1つの子が1度に1リクエストを処理する（ここはmod_phpと同じ）。何回叩いてもPIDが使い回されること、静的ファイルのリクエストではPHP-FPMの子が1つも動かないことを確かめる
   - 読むもの: nginxの `worker_processes`・`worker_connections`・`keepalive_timeout`、PHP-FPMのプールの設定（`pm = dynamic / static / ondemand`、`pm.max_children`・`pm.start_servers`・`pm.min_spare_servers`・`pm.max_spare_servers`・`pm.max_requests`）と、day16のpreforkの設定（`StartServers`・`MaxRequestWorkers`・`MaxConnectionsPerChild`）との対応表、`user` / `group`（nginxのworkerとPHP-FPMの子が、それぞれ誰で動くか）
3. **FastCGIを覗く**: nginxを通さずに、`cgi-fcgi`（または小さなスクリプト）でPHP-FPMに直接頼み、FastCGIが「環境変数（パラメーター）と本文を送り、標準出力を受け取る」CGIと同じ形をしていることを確かめる。TCP（`php:9000`）とUnixドメインソケット（`/run/php/php-fpm.sock`）の違いと速さを比べる。PHP-FPMの状態ページ（`pm.status_path`）と `ping.path` で、いま何個の子が働いているかを見る
   - 読むもの: FastCGIのレコードの種類（`BEGIN_REQUEST`・`PARAMS`・`STDIN`・`STDOUT`・`END_REQUEST`）、状態ページの各項目（`active processes`・`idle processes`・`listen queue`・`max children reached`・`slow requests`）、9000番ポートを外に公開してはいけない理由（誰でも任意のPHPファイルを実行させられる）
4. **`.htaccess` からの書き直し**: day16で `.htaccess` に書いていたものを、nginxの設定に移す
   - アップロード先でPHPを止める（day16ステップ9の守りの3枚目）: nginxで書き直さないと、`/uploads/x.php` がそのままPHP-FPMに渡って動くことを確かめてから、`location` で止める。`location` の選ばれ方（前方一致と正規表現の優先順位）で、書いたはずの守りが効かない書き方も試す
   - パス名の落とし穴: `/uploads/cat.jpg/x.php` のようなURLで、PHP-FPMが `cat.jpg` を実行してしまう古い事故（`cgi.fix_pathinfo`）を再現し、`try_files $uri =404` と `security.limit_extensions` で止める
   - きれいなURL: `mod_rewrite` の `RewriteCond %{REQUEST_FILENAME} !-f` を、`try_files $uri $uri/ /index.php?$args` に書き直す
   - 設定を変えたら `nginx -t` と `nginx -s reload` が要る（day16の `.htaccess` はリクエストのたびに読まれていた。ステップ5の3つの層のどこにあたるか）
   - 読むもの: `location` の種類（`=`・`^~`・`~`・`~*`・前方一致）と選ばれる順番、`try_files` の動き、`cgi.fix_pathinfo` と `security.limit_extensions` の既定値、day16の `uploads/.htaccess` と新しい `location` を並べて読む
5. **同時接続と遅いクライアント（LEMPが広まった理由）**: Apache + prefork（day16）は、1つの接続が1つの子プロセスを占める。Keep-Aliveで何もしていない接続や、ゆっくり送ってくるクライアントも、その間ずっと子を1つ占める。同じことをnginxにすると、nginxは接続をイベントループで安く持ち、リクエストを全部受け取ってからPHP-FPMに渡す（バッファリング）ので、PHPの子は待たされない。手元だけで、何もしない接続を数百本張る・本文を少しずつ送る（slowloris風）を day16のApacheとnginxの両方に試し、子の数・メモリ・ほかの人のリクエストの待ち時間を比べる。**nginxのアクセスログに時間を出す**（`$request_time`＝クライアントとのやりとりも含めた全体、`$upstream_response_time`＝PHP-FPMにかかった時間）と、遅いクライアントの時は前者だけが長く、後者は短いままになるはず。本番で「遅い」と言われた時に、クライアント側・nginx・PHPのどこで時間がかかったかを最初に見る場所なので、ここで形を作っておき、以降のステップでも使う
   - 読むもの: C10K問題（1台で1万の同時接続をさばく）と、スレッド・プロセスを接続ごとに持つ形とイベントループ（`epoll`）の違い、nginxの `client_body_buffer_size`・`fastcgi_buffering`・`client_body_timeout`・`send_timeout`、Apacheの `KeepAliveTimeout`・`RequestReadTimeout`、`log_format` の書き方と主な変数（`$request_time`・`$upstream_response_time`・`$upstream_connect_time`・`$upstream_addr`・`$status`）、クライアントが待ちきれずに切った時の **499**（nginx独自のステータス）
6. **詰まった時（502・504とslowlog）**: PHP-FPMの子をすべて埋めると何が起きるかを確かめる。`pm.max_children` を小さくして重いページ（`sleep`）を同時に叩き、待ちの列（`listen queue`）が伸びる・`max children reached` が数えられる・nginxが **504**（PHPからの返事が遅い）を返すのを見る。PHP-FPMを止めると **502**（そもそもつながらない）になる違いも見る。PHP-FPMの slowlog で、遅いリクエストがどの関数で止まっていたか（スタックトレース）が残ることを確かめる。ステップ5のアクセスログでも、504の行の `$upstream_response_time` がタイムアウトの秒数で止まっているのを見る
   - 読むもの: `request_terminate_timeout`・`request_slowlog_timeout`・`slowlog`、nginxの `fastcgi_read_timeout`・`fastcgi_connect_timeout`、502と504の違い、`pm.max_children` をメモリから決める計算（子1つのメモリ × 数 < 使えるメモリ）
7. **プールを分ける（1台に複数のアプリ）**: PHP-FPMのプールを2つにして、掲示板と別のアプリを別のユーザー・別の `php.ini` の値（`php_admin_value`）・別の子の数で動かす。片方が詰まっても、もう片方は動き続けることを確かめる。day16で見たレンタルサーバーの「1台を大勢で使う」危うさを、プールでどこまで分けられるか。IISのアプリケーションプールとの対応もここで整理する
   - 読むもの: プールの設定の `[www]` の書き方、`listen`・`user`・`php_admin_value` と `php_value` の違い（day16の `.htaccess` の `php_value` と比べる）、`open_basedir`
8. **PHPを2台にして振り分ける（ロードバランスとセッション）**: PHP-FPMのコンテナを2つにして、nginxの `upstream` で順番に振り分ける。day16で「セッションは2台で共有できない」と書いたものを実際に起こす。セッションファイルが台ごとに別なので、フォームを表示した台と投稿を受けた台が違うと、CSRFトークンが合わずに投稿が断られるはず。直し方を比べる: 同じ人をいつも同じ台に送る（`ip_hash`・スティッキーセッション）か、セッションを共有の置き場所（Redis・MySQL）に移すか。片方の台を止めた時に、nginxがもう片方だけに送り続けるか（`max_fails`・`fail_timeout`）、アップロードした画像はどちらの台にあるか（ファイルも共有の問題になる）も見る。アクセスログの `$upstream_addr` で、どちらの台が受けたかを確かめる
   - 読むもの: `upstream` の書き方と振り分け方（ラウンドロビン・`least_conn`・`ip_hash`・`weight`）、`session.save_handler`・`session.save_path`（ファイルからRedisへ）、ステートレスにする（状態をアプリのプロセスの外に出す）という考え方と、day14のGo・day13のBaaSの状態の持ち方との比較
9. **nginxでキャッシュする（速くなる・漏れる）**: `fastcgi_cache` で、PHPの結果をnginxに1秒だけ持たせる（マイクロキャッシュ）。一覧ページの `ab` の数字が桁で変わるのを見る。続けて、**キャッシュしてはいけないものまでキャッシュする事故**を手元で起こす: セッションのCookieを持つページ（CSRFトークン入りのフォーム）をキャッシュすると、別の人に前の人のトークンや `Set-Cookie`（セッションID）が配られるはず。投稿の直後に自分の投稿が見えない（古い一覧が返る）ことも見る。Cookieがある時・POSTの時はキャッシュしない（`fastcgi_cache_bypass`・`fastcgi_no_cache`）、キーの決め方、で直す。ブラウザ向けのキャッシュ（静的ファイルの `Cache-Control`・`expires`）とは別物であることも整理する
   - 読むもの: `fastcgi_cache_path`・`fastcgi_cache_key`・`fastcgi_cache_valid`・`fastcgi_cache_use_stale`・`fastcgi_cache_lock`、レスポンスに出す `X-Cache-Status`（`HIT`・`MISS`・`BYPASS`）、PHPのセッションが送る `Cache-Control: no-store`（`session.cache_limiter`）をnginxがどう扱うか
10. **速さ**: day16と同じ `ab` で、静的ファイル（nginx）・最小のPHP（PHP-FPM）・掲示板を測り、day16（Apache + mod_php）・day15（CGI）・day14（Go）と並べる。同時接続数（`-c`）を増やしていった時の伸び方と、メモリの使い方も比べる。Apache event MPM + PHP-FPM の形も同じように測り、「nginxにしたから」と「PHPを分けたから」を分ける。持続的な接続で `max_connections` に届いた day16の問題が、`pm.max_children` で抑えられることも確かめる
    - 読むもの: nginxの `sendfile`・`tcp_nopush`・`open_file_cache`、OPcacheがPHP-FPMの子の間で共有されること（day16のmod_phpと同じか）、`ab` の出力の読み方（day15・16の復習）
11. **止めずに入れ替える（デプロイ）**: `ab` でリクエストを流し続けながら、`nginx -s reload` と PHP-FPMの reload（`kill -USR2`）をして、失敗するリクエストが出るかを確かめる（古いworkerは今のリクエストを終えてから終わる）。続けて、本番でよく使う形を試す: OPcacheの `opcache.validate_timestamps=0`（ファイルが変わったかを確かめに行かない。速い）にすると、PHPのファイルを書き換えても**古いコードが返り続ける**。リリースごとにフォルダを作り、`current` のシンボリックリンクを切り替える形（Capistrano・Deployerの形）と、その時にOPcacheとパスのキャッシュ（`realpath_cache`）が古いフォルダを指したままになる落とし穴、`$realpath_root` で直すことを確かめる。day16の「ファイルを置けば動く」が、速さのためにどう崩れるか
    - 読むもの: nginxの `reload` で親・workerに何が起きるか（設定を読み直して新しいworkerを作る）、PHP-FPMの `USR2`（graceful reload）と `process_control_timeout`、`opcache.validate_timestamps`・`opcache.revalidate_freq`・`opcache_reset()`、`fastcgi_param SCRIPT_FILENAME` を `$document_root` ではなく `$realpath_root` で渡す理由
12. **WordPressを載せる**: 公式のWordPressのファイルをこのLEMPに置き、MySQLにユーザーとDBを作って、インストールまで進める。パーマリンクを「投稿名」にすると、Apacheでは WordPress が自分で `.htaccess` を書いて動くが、nginxでは404になることを確かめ、`try_files` で直す。ログイン画面（`wp-login.php`）への総当たりを、nginxの `limit_req` で絞る
    - 読むもの: WordPressが書き出す `.htaccess` の中身と、それに当たるnginxの設定、`limit_req_zone`・`limit_req` の書き方（`burst`・`nodelay`）、`.htaccess` 頼みのプラグイン（キャッシュ・セキュリティ系）がnginxでは効かないこと
13. **Linuxに積み上げる（day16との差だけ）**: day16ステップ12と同じUbuntuに `apt` で `nginx php-fpm php-mysql mariadb-server` を入れる。違いだけを見る: PHP-FPMが独立したsystemdのサービス（`php8.x-fpm`）になる、つなぎ先が Unixソケット（`/run/php/php8.x-fpm.sock`）、`php.ini` が FPM用（`/etc/php/8.x/fpm/`）にもう1つ増える、nginxの `sites-available`・`sites-enabled`（`a2ensite` に当たるコマンドはなく、シンボリックリンクを自分で作る）
    - 読むもの: Ubuntuの `/etc/nginx/sites-available/default` の中のPHPの書き方（コメントアウトされた例）、`snippets/fastcgi-php.conf`
14. **まとめ**: day15（CGI）・day16（LAMP）・day14（Go）と並べて、LEMPで楽になったもの・新しく増えた落とし穴の一覧。今もApacheが残っている理由（`.htaccess`・レンタルサーバー）と、nginxが増えた理由。次の時代（MVCフレームワーク）へのつながり

## ステップ1: 準備（nginxとPHP-FPMを分けて動かす）

Composeを3つのコンテナにした（`compose.yaml`）。`web`は公式の`nginx:1.30-alpine`（nginx 1.30.6）、`php`は公式の`php:8.5-fpm`（PHP 8.5.11。`php/Dockerfile`）、`db`はday16と同じ`mysql:9.7`。day16の`bbs.php`・`db.php`・`info.php`・`env.php`・`db/init/`をコピーした（`bbs.php`はタイトルだけ「LEMP掲示板」に変えた）。`http://localhost:8083/bbs.php`で開く。nginxの設定は`nginx/default.conf`の1つだけで、本体の`nginx.conf`（workerの数・ログの形）は公式イメージのものをそのまま使う。

### 用語

| 用語 | 意味 |
|---|---|
| FastCGI | Webサーバーと、アプリを実行するプロセスの間の決まり。CGIと同じく「環境変数（パラメーター）と本文を渡し、出力を受け取る」形だが、プロセスを常駐させたまま、ソケット越しに何度も頼める |
| PHP-FPM | FastCGIで頼まれてPHPを実行するプロセスの集まり（FastCGI Process Manager）。親（master）が子（worker）のプールを管理する。Webサーバーは入っていない |
| プール | 同じ設定（ユーザー・子の数・`php.ini`の上書き）で動く子の集まり。設定ファイルの`[www]`が1つのプール（ステップ7で分ける） |
| `location` | nginxで「このURLならこう処理する」を書く単位。`location ~ \.php$`は「`.php`で終わるURL」（`~`は正規表現） |

### 分かったこと

- **掲示板はそのまま動く**: 投稿（303）・一覧・絵文字・削除キー違いの403・削除（303）・CSRFトークンなしの403が、day16と同じに返った。アプリのコードは1行も変えていない
- **nginxからPHPに渡すのは3行**（`nginx/default.conf`）: `location ~ \.php$`の中に、`fastcgi_pass php:9000`（頼む相手。`php`はComposeのサービス名）、`fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name`（実行するファイルのパス）、`include fastcgi_params`（残りの環境変数）。`fastcgi_params`の中身は`QUERY_STRING`・`REQUEST_METHOD`・`REMOTE_ADDR`・`GATEWAY_INTERFACE CGI/1.1`など、**day15の`env.cgi`で見た名前がそのまま並ぶ**。公式イメージには`fastcgi.conf`もあり、違いは`SCRIPT_FILENAME`の1行が入っているかだけ（`fastcgi_params`を使う時は自分で書く）
- **PHPから見るとFPM**: `phpinfo()`のServer APIは`FPM/FastCGI`（day16は`Apache 2.0 Handler`）。`php.ini`の場所はday16と同じ`/usr/local/etc/php/php.ini`
- **`$_SERVER`には2か所から来た値が混ざる**: nginxが渡した値（`SERVER_SOFTWARE=nginx/1.30.6`、`SERVER_ADDR`=nginxのコンテナのIP、`REMOTE_ADDR`=nginxから見た接続元、`SCRIPT_FILENAME`）と、PHP-FPMのコンテナ自身の値（`HOSTNAME`=phpのコンテナ、`USER=www-data`、環境変数）。`REMOTE_ADDR`はnginxのIPではなく、nginxに接続してきた側のIP（nginxがFastCGIのパラメーターで渡すため）
- **PIDは使い回される**: 20回叩くと、PID 7と8が10回ずつ受けた。公式イメージのプールは`pm = dynamic`・`pm.start_servers = 2`・**`pm.max_children = 5`**（同時に5リクエストまで。day16のpreforkの`MaxRequestWorkers 150`よりずっと少ない。ステップ2・6）
- **静的ファイルはPHP-FPMに届かない**: `static.txt`はnginxのログにだけ残り、PHP-FPMのログには出なかった。`.php`は両方のログに残り、PHP-FPM側の接続元は`172.23.0.4`（nginx）。day16のApacheは静的ファイルも同じ子プロセス（PHP入り、1つ約17 MB）が返していた
- **両方のコンテナに`public/`が要る理由**: 片方ずつ外して確かめた

  | 外したもの | 静的ファイル | `.php` |
  |---|---|---|
  | phpのコンテナの`public/` | 200 | **404 `File not found.`**（PHP-FPMが、渡されたパスのファイルを開けない） |
  | webのコンテナの`public/` | 404 | **200のまま動く** |

  nginxは`.php`のファイルがあるかを確かめずに、パスだけをPHP-FPMに渡している。PHP-FPMは受け取ったパスを自分のコンテナで開く。nginxの側にPHPのファイルがなくても動くことは、ステップ4の`try_files`（ファイルがあるかをnginxで確かめる）と`cgi.fix_pathinfo`の話につながる
- **待ち受けは`listen = 9000`**: PHP-FPMの元の既定は`127.0.0.1:9000`（同じマシンからだけ）。nginxが別のコンテナにいるので、公式イメージは全部のインターフェースで受ける`9000`に変えている（`php-fpm.d/docker.conf`）。だから9000番はComposeのネットワークの外に出さない（`ports`に書かない。ステップ3）

### 環境変数と`clear_env`

アプリは`getenv('DB_HOST')`などでDBの接続先を読む（day16と同じ）。PHP-FPMには、子に環境変数を渡すかどうかの設定`clear_env`がある。

| 設定 | `getenv('DB_PASSWORD')` | `$_SERVER['DB_PASSWORD']` | `HOSTNAME`・`PATH` |
|---|---|---|---|
| `clear_env = yes`（PHP-FPMの既定） | 空 → **DBにつなげない**（`host=`が空でUnixソケットを探し`[2002] No such file or directory`） | なし | なし |
| `clear_env = no`（**公式イメージ**） | `app-pass` | **`app-pass`** | あり |
| `clear_env = yes` + `env[DB_PASSWORD] = $DB_PASSWORD` | `app-pass` | **`app-pass`** | なし |
| （day16 mod_php） | `app-pass` | なし | `PATH`だけあり |

- PHP-FPMの既定は「子に環境変数を渡さない」。Dockerは設定を環境変数で渡すのが普通なので、公式イメージは`clear_env = no`にしている
- **PHP-FPMでは、渡した環境変数が`$_SERVER`にも入る**（day16のmod_phpでは`getenv()`でしか見えなかった）。`$_SERVER`を丸ごと表示するデバッグ画面やエラーページ（フレームワークの開発用のエラー画面によくある）を本番に残すと、DBのパスワードが画面に出る。`env[...]`で必要なものだけに絞っても、絞ったもの自体は`$_SERVER`に出る。守りは「そういう画面を公開しない」ことと、`phpinfo()`を置かないこと（`public/envcheck.php`で確かめた）

## ステップ2: プロセスの形（nginxのイベントループと、PHP-FPMのプール）

`php/Dockerfile`に`ps`（procps）を足し、day16の`slow.php`（1秒かけて返す）・`static.html`をコピーした。

### プロセスの木

| | 親 | 子 | 1つのメモリ（RSS） | 子1つが同時に持つもの |
|---|---|---|---|---|
| nginx | master（root） | worker 8つ（nginx。`worker_processes auto`＝CPUの数） | 約2.8 MB | **多くの接続**（既定で1024まで） |
| PHP-FPM | master（root） | 子 2〜5（www-data） | 約10〜14 MB | 1リクエスト |
| （day16）Apache prefork | 親（root） | 子 5〜150（www-data、PHP入り） | 約17 MB（大半は親と共有） | 1接続 |

nginxのworkerとPHP-FPMの子は別々のコンテナの別々のプロセスで、親子ではない。workerはFastCGIでPHP-FPMに頼むだけ。

### 設定の対応（day16のpreforkとPHP-FPMの既定値）

`php-fpm -tt`で、実際に効いている値を出せる。

| 意味 | Apache prefork | PHP-FPM（`pm = dynamic`） |
|---|---|---|
| 起動時の子の数 | `StartServers 5` | `pm.start_servers = 2` |
| 空いている子を最低いくつ置くか | `MinSpareServers 5` | `pm.min_spare_servers = 1` |
| 空いている子をいくつまで残すか | `MaxSpareServers 10` | `pm.max_spare_servers = 3` |
| **子の上限（＝同時に処理できる数）** | `MaxRequestWorkers 150` | **`pm.max_children = 5`** |
| 1つの子が何回処理したら作り直すか | `MaxConnectionsPerChild 0`（しない） | `pm.max_requests = 0`（しない） |
| 1秒に増やせる子の数 | 倍々で32まで | `pm.max_spawn_rate = 32` |

`pm`には、`static`（いつも`max_children`の数だけ置く）と`ondemand`（リクエストが来た時だけ作り、`pm.process_idle_timeout`の10秒使われなければ消す）もある。

### 問い（実験で確かめた）

- **1秒かかるページを20件同時に送ると**（各リクエストが終わった時刻を記録）:

  | | 終わり方 | 全部が終わるまで |
  |---|---|---|
  | PHP-FPM `pm = dynamic`（子2から） | 最初の1秒は2件だけ。子は2→3→4→5と増え、5で止まる（ログに`server reached pm.max_children setting (5)`） | 約5.7秒 |
  | PHP-FPM `pm = static`（子5で固定） | 1秒ごとにきっちり5件ずつ | 4.1秒 |
  | （day16）Apache prefork | 最初は5件ずつ、子が5→11と増えて後半は速まる | 約3.9秒 |

  PHPのページだけを見ると、nginx + PHP-FPMにしても速くならない。子の上限（公式イメージは5）が、同時に処理できる数をそのまま決める

- **その負荷の最中に、ほかのリクエストを送ると**（2回測って同じ傾向）:

  | | 負荷中の`static.html` | 負荷中の`env.php`（速いPHP） |
  |---|---|---|
  | （day16）Apache prefork | **2.7秒待つ** | 2.7秒待つ |
  | nginx + PHP-FPM | **0.005秒** | 3.8秒待つ |

  Apacheは、静的ファイルもPHPも同じ子の列に並ぶので、PHPが詰まると画像やCSSも待たされる。nginxは静的ファイルを自分で返すので、PHPが詰まっても静的ファイルは影響を受けない。PHPのリクエストは、PHP-FPMの列（子が空くのを待つ）に並ぶ

- **nginxのworkerは、同時にいくつの接続を持てるか**: workerは子プロセスを持たず、1つのプロセスがイベントループ（OSの`epoll`に「どれかの接続にデータが来たら起こして」と頼み、来た接続から順に少しずつ処理する）で多くの接続を同時に持つ。上限は`worker_connections`（既定1024）で、全体では`worker_processes`×`worker_connections`（ここでは8×1024）。worker 1つ・`worker_connections 16`に絞って確かめた:
  - **何もしない接続を20本**: 上限を超えても`static.html`は200で返った。`16 worker_connections are not enough, reusing connections`と出て、**まだ何も送ってこない接続から閉じて枠を空けた**（20本のうち8本が閉じられた）
  - **`slow.php`を12件同時**: 7件だけ処理され、5件は**応答なしで切られた**（curlは`Empty reply from server`）。ログは`[alert] 16 worker_connections are not enough`だけで、**アクセスログには残らない**。PHPに渡すリクエストは、ブラウザとの接続1本＋PHP-FPMへの接続1本の**2本**を使うので、16本では7件ほどが限度
  - 既定（8×1024）に戻して**何もしない接続を2000本**張ると、workerのメモリは8つの合計で約1.1 MB増えただけ（1本あたり1 KBに満たない）で、`static.html`は4 msで返った。開けるファイルの数の上限（`ulimit -n`）はコンテナの中で1048576

## ステップ3: FastCGIを覗く

`php/Dockerfile`に`cgi-fcgi`（libfcgi-bin）を足し、nginxを通さずに9000番へ直接頼んだ。最小のPHP（`public/hello.php`）も足した。

### 分かったこと

- **FastCGIはCGIと同じ形**: `REQUEST_METHOD`・`SCRIPT_FILENAME`・`QUERY_STRING`などの環境変数（パラメーター）を送り、PHPの出力（ヘッダー＋本文）を受け取る。day15のCGIと渡すものは同じで、違いは「プロセスを起動し直さず、常駐した子にソケット越しに何度も頼める」こと。`SCRIPT_NAME=/env.php`・`SCRIPT_FILENAME=/var/www/html/env.php`・`QUERY_STRING=q=直接`を渡すと、`$_GET['q']`に「直接」が入って返った
- **`SCRIPT_FILENAME`は、頼む側（＝普段はnginx）が決める**。9000番に直接つなげる者は、これを自由に書ける:

  | 頼み方 | 結果 |
  |---|---|
  | nginx越しに `/opt/secret/admin.php`（ドキュメントルートの外） | 404（nginxの`root`の下にないので、nginxが渡さない） |
  | 9000番へ直接 `SCRIPT_FILENAME=/opt/secret/admin.php` | **実行された**。`getenv('DB_PASSWORD')`の中身まで返った |

  nginxは「`root`の下のファイルだけ」を渡す門番になっている。その門を飛ばして9000番に直接つなげると、**ファイルシステムの中の任意のPHPを実行できる**。だから9000番はComposeのネットワークの外に出さない（`ports`に書かない）。クラウドやレンタルサーバーで、FPMのポートをうっかり公開すると、これがそのまま侵入口になる
- **拡張子の縛りがもう1枚ある**: 画像のふりをしたPHP（`cat.jpg`。day16ステップ9のポリグロット）を、9000番へ直接`SCRIPT_FILENAME=.../cat.jpg`で頼むと、**403 `Access denied`**で止まった。PHP-FPMの既定`security.limit_extensions = .php .phar`が、`.php`・`.phar`以外を実行しないため。`SCRIPT_FILENAME`を自由に書ける者でも、`.jpg`は動かせない（`.php`なら動く）
- **`cgi.fix_pathinfo`は、今は既定で`false`**（昔は`1`）。`/uploads/cat.jpg/x.php`のようなURLで、存在しない`x.php`からパスを削って`cat.jpg`を実行してしまう古い事故は、今の既定では起きない。ステップ4で、`try_files`も合わせて多重に止める
- **Unixソケットには権限がある**: ソケットを`listen.owner=www-data`・`0660`で作ると、nginxのworker（ユーザー`nginx`）はつなげず**502**になった。`listen.mode=0666`か、nginxを同じグループに入れると通る。TCPにはこの権限の調整がない（代わりにポートが誰からでも見える危うさがある）

### 問い（実験で確かめた）

- **TCP（`php:9000`）とUnixドメインソケット（`/sock/php.sock`）で速さは変わるか**: 最小の`hello.php`を`ab -n 3000 -c 10`（子5つ固定）で、3回ずつ:

  | つなぎ方 | スループット | 全体の平均 | p99 |
  |---|---|---|---|
  | TCP | 約4,200 req/s | 0.24 ms | 6〜7 ms |
  | Unixソケット | 約5,000 req/s | 0.20 ms | 5 ms |

  Unixソケットの方が約2割速い。TCPはループバック（同じマシンの中）でも、カーネルのネットワーク処理（TCPの手続き・ポートの管理など）を通る。Unixソケットはカーネル内のやりとりだけで、その分が要らない。ただし差が効くのはPHPがほぼ何もしない時だけで、DBにつなぐ`bbs.php`では、DBの往復に埋もれてほぼ見えないはず（ステップ8で確かめる）。TCPには「別のマシンのPHP-FPMにも渡せる」利点があり、これがステップ8のロードバランスにつながる

## ステップ4: `.htaccess` からの書き直し

day16で`uploads/.htaccess`に書いた守りや`mod_rewrite`を、nginxの設定（`nginx/default.conf`）に移した。`.htaccess`はコピーしてあるが、**nginxは読まない**。

### 分かったこと

- **守りは黙って外れる**: day16の`uploads/.htaccess`（`.php`を`Require all denied`）はファイルごとコピーされているのに、nginxに替えた時点で`/uploads/shell.php`が実行され、`id`が返った（Webシェル復活）。Apacheからnginxに替える時、`.htaccess`に書いた設定は1つも引き継がれない
- **`location`の優先順位の落とし穴**: 素直に`location /uploads/ { deny all; }`と書くと、**逆のことが起きた**:

  | | `/uploads/shell.php`（止めたい） | `/uploads/cat.jpg`（画像。返したい） |
  |---|---|---|
  | `location /uploads/`（素のprefix） | **通ってしまう**（実行された） | 403（止まる） |
  | `location ~ ^/uploads/.*\.php$`（正規表現を前に） | 403 | 200 |

  nginxは、正規表現の`location`（`~`）を、素のprefixの`location`より優先する。だから`\.php$`の規則が勝ち、`/uploads/`のdenyは`.php`に効かない。守りたい`.php`は通り、止める必要のない画像だけ止まる、という一番まずい形になる。正しくは、`.php`を止める正規表現を、一般の`\.php$`より**前に**書く（正規表現どうしは書いた順で、最初に当たったものが勝つ）
- **`try_files $uri =404`で、存在しないパスを渡さない**: `.php`のlocationに`try_files $uri =404`を足すと、実在するファイルの時だけPHP-FPMに渡し、なければnginxが404を返す。これで`/uploads/cat.jpg/x.php`（存在しない）は**403**（uploadsの規則）/404になり、PHP-FPMに届かない。ステップ3で見た`cgi.fix_pathinfo`の事故の、nginx側からの止め方
- **古典的なpathinfo攻撃の成立条件**（ステップ3の続き。当時の設定を再現して確かめた）:

  | 設定 | `/uploads/cat.jpg/x.php` |
  |---|---|
  | 今の既定（`cgi.fix_pathinfo=0`・`limit_extensions=.php .phar`） | `Access denied`（PHP-FPMが拒否）/ `try_files`で404 |
  | 当時（`cgi.fix_pathinfo=1`・`limit_extensions`空） | **`cat.jpg`が実行された**（`id`が返った） |

  PHP自身の既定が2つとも安全側に変わり、さらにnginxの`try_files`で止める。1枚ではなく重ねる（day16ステップ9の「守りを3枚」と同じ考え方）
- **きれいなURL**: day16の`mod_rewrite`の定番（`RewriteCond %{REQUEST_FILENAME} !-f`＝実在するファイルは書き換えない）は、nginxでは`try_files $uri $uri/ /index.php?$args`に当たる。`/posts/3`（実在しない）は`index.php`が受け、`$_SERVER['REQUEST_URI']`に`/posts/3`が入った。実在する`bbs.php`はそのまま実行される
- **設定の反映は`reload`が要る**: `.htaccess`はリクエストのたびに読み直されていた（day16。ステップ1の3つの層でいう「リクエストごと」）。nginxの設定は起動時に1度読むだけで、変えたら`nginx -s reload`（または`nginx -t`で確認してから）が要る。ステップ11の「止めずに入れ替える」につながる

## ステップ5: 同時接続と遅いクライアント（LEMPが広まった理由）

遅いクライアント（HTTPのヘッダーを完成させずに保持し続ける＝slowloris風）を同時に張り、その最中の通常リクエストを、day16（Apache。子の上限を10に絞って見やすくした）とday17（nginx）で比べた。

### 分かったこと

- **遅い接続20本を保持しながら、通常の`bbs.php`を測る**:

  | | 遅い20本を抱えている間のプロセス | 通常リクエスト |
  |---|---|---|
  | day16 Apache（prefork、子の上限10） | 子が9〜10（上限）まで埋まる | **1本目が10秒でタイムアウト（`000`）**、2本目0.8秒、以降回復 |
  | day17 nginx | worker 8のまま・PHP-FPMの子は2のまま（**遅い接続はPHP-FPMに届かない**） | 全部3〜6 ms |

  Apacheは「1接続＝子1つ」なので、何もせずヘッダーを送り続けるだけの接続でも子を1つずつ占める。20本来ると上限10の子が埋まり、正当な利用者が子の空きを待たされる（これがslowloris攻撃の仕組み。少ない帯域でサーバーを止められる）。nginxは接続をイベントループで安く持ち（ステップ2で2000本を1 MBで持てた）、**リクエストが完成するまでPHP-FPMに渡さない**ので、PHPの枠（子5つ）は遅い接続に一切食われない
- **どちらにも遅延対策はある（が、考え方が違う）**: Debianの標準Apacheは`mod_reqtimeout`が既定で有効（`RequestReadTimeout header=20-40`＝ヘッダーを20〜40秒で送り終えないと切る）。だから上の実験でも、20秒ほどで遅い接続が切られ、通常リクエストが回復した。nginxは`client_header_timeout`（既定60秒）で同じように切る。違いは、**Apacheは「切るまで子を1つ占める」のに対し、nginxは「切るまで持っていてもほぼ無料」**なこと。対策があっても、占める単位が違う
- **本文のバッファリング**: nginxは、リクエストの本文を全部受け取ってからPHP-FPMに渡す（`fastcgi_buffering`、`client_body_buffer_size`）。だから、本文をだらだら送ってくる客がいても、PHP-FPMの子はその間ずっと待たされず、本文が揃った一瞬だけ働く。Apache + mod_phpは、受け取っている間ずっとPHP入りの子が付きっきりになる。「遅いクライアントを、Webサーバーの安い層で吸収し、高い層（PHPの実行）に伝えない」のがLEMPの要点
- **なぜLEMPが広まったか**: 2000年代後半、常時接続やモバイルで「開いているだけ・遅い」接続が増えた。Apache preforkは1接続1プロセスでこれに弱く、nginxのイベントループが「同時接続は多いが、1本あたりは軽い」世界に合った。day3・day6で前段に置いたnginxも同じ役目（静的配信と、遅い接続の吸収）

## ステップ6: 詰まった時（502・504とslowlog）

子2つ（`pm = static`）・`fastcgi_read_timeout 3s`・`fastcgi_connect_timeout 2s`・`slowlog`（`request_slowlog_timeout 2s`）・状態ページ（`pm.status_path`）にして確かめた。

### 502と504はどう違うか

| 状況 | nginxから見ると | 返るもの | ログ |
|---|---|---|---|
| PHPの返事が遅い（`sleep10.php`、読み取り3秒超） | **つないだが、返事が来ない** | **504** Gateway Timeout（3秒で） | `upstream timed out ... while reading response header` |
| 待ち受けポートに誰もいない（閉じたポートへ） | **そもそもつなげない**（接続拒否） | **502** Bad Gateway（即） | `connect() failed (111: Connection refused)` |
| 相手のホストごと落ちている（コンテナ停止） | つなごうとして返事なし | **504**（`fastcgi_connect_timeout`で。拒否が返らないため） | `connect() failed (110: timed out)` |

- **502＝つなげない、504＝つないだが遅い**、が基本。ただし「ホストごと落ちている」時は、接続拒否（即502）ではなく**無応答の接続タイムアウト（504）**になる。502を見たら「相手は生きているが門が閉じている（FPMだけ落ちた・ポート違い）」、504を見たら「相手が重い、または居ない」と当たりをつける
- 利用者には、どちらも「エラーページ」にしか見えない。**切り分けはログでしかできない**。nginxのエラーログに出る`connect() failed`か`upstream timed out`かが、最初の手がかり

### 子が足りない時（状態ページ）

子2つを`sleep`で埋め、その最中に`pm.status_path`を見た:

```
active processes:     2      ← 2つとも働いている
listen queue:         1      ← 空く子を待っている数（OSのソケットの待ち行列）
max listen queue:     3      ← これまでの待ち行列の最大
max children reached: N      ← 「子が上限に達して増やせなかった」回数（pm=dynamicで増える）
```

- 子が全部埋まると、次のリクエストは**listen queue**（OSが預かる待ち行列、既定`listen.backlog`大きめ）に並ぶ。空く前に`fastcgi_read_timeout`を超えれば504。つまり「504が出る」「`listen queue`が伸びる」「`max children reached`が増える」はワンセットで、**子の数が足りないサイン**。対処は`pm.max_children`を増やす（ただしメモリと相談。ステップ8）
- 状態ページは監視の要（day10のPrometheusのexporterが読むのもこれ）

### slowlog（遅いリクエストの中身）

`request_slowlog_timeout 2s`で、2秒を超えたリクエストが記録された:

```
WARNING: [pool www] child 8, script '/var/www/html/sleep10.php' (request: "GET /sleep10.php") executing too slow (2.4 sec), logging
```

- **「どのスクリプトが、何秒で、まだ終わっていないか」**が、PHPのコードを変えずに分かる。設定を本格的にすると、止まっている関数のバックトレース（どの行で待っているか）まで出せる。「このページだけ時々遅い」を、当て推量でなく実物で追える。day16のMySQLのスロークエリログ（遅いSQL）の、PHP版にあたる
- `request_terminate_timeout`を併せて設定すると、長すぎるリクエストを強制終了できる（暴走した1本が子を占め続けるのを防ぐ）

## ステップ7: プールを分ける（1台に複数のアプリ）

PHP-FPMのプールを2つにした（`www`＝掲示板・9000・`www-data`、`appb`＝別アプリ`public/appB/`・9001・ユーザー`appb`・メモリ32M・`open_basedir`）。nginxは`/appB/`を9001、それ以外の`.php`を9000へ振り分ける。

### プールで分けられるもの・分けられないもの

| | 分けられるか | 確かめたこと |
|---|---|---|
| **ユーザー** | ○ | `www`は`www-data`、`appb`は`appb`で動いた（`ps`）。穴が開いても、相手のファイルを相手の権限で触れない |
| **ファイルの見える範囲**（`open_basedir`） | ○ | appBから`/var/www/html/db.php`を読もうとすると`Operation not permitted`。自分のフォルダの外が見えない |
| **1リクエストのメモリ上限**（`php_admin_value[memory_limit]`） | ○ | 50MB確保を、main（128M）は成功、appB（32M）は`Allowed memory size exhausted`で停止。片方の設定を変えても、もう片方に影響しない |
| **子の数＝同時実行の枠**（`pm.max_children`） | ○ | `www`を`sleep`で2つとも埋めると、**同じプールの別ページ（`whoami.php`）は3秒でタイムアウト**。でも**別プールのappBは0.02秒で応答**。片方のアプリが詰まっても、もう片方の処理枠は食われない |
| **CPU**（計算の取り分） | **×** | コンテナを1コアに絞ると、mainの固定計算（400M回）は単独2.05秒→appBも計算中だと**4.17秒**。別プールでもCPUは奪い合う |
| **ホスト全体のメモリ** | **×** | `memory_limit`は「1リクエストの上限」。appbの子が何個も上限いっぱい使えば、ホストのRAMは食い尽くせる。プールは総量を仕切らない |

### 分かったこと

- **プールが分けるのは「処理の枠・権限・1リクエストのメモリ上限」**。day16で見た「`.htaccess`で1人が重い処理をすると全員が巻き込まれる」のうち、**「子の枠の食い合い」は防げる**（appBがいくら詰まっても、掲示板は自分の子2つで動き続ける）。これがプールを分ける一番の価値で、IISのアプリケーションプールと同じ狙い（アプリごとに`w3wp`を分け、1つが落ちても他に波及させない）
- **CPUとホストのRAMは、プールでは仕切れない**。別プールでも同じ1台のCPU・RAMを奪い合う。これを仕切るのは**コンテナ（cgroups）の方の仕事**（`cpus`・`mem_limit`）。実際、CPUを1コアに絞ったのはComposeの`cpus`で、プールの設定ではない。「プール＝アプリの実行の分離」「コンテナ＝資源（CPU・RAM）の分離」と層が分かれている
- **IISとの対応**: PHP-FPMのプール ≒ IISのアプリケーションプール（アプリごとの実行の枠・ID）。`pm.max_children` ≒ アプリプールの最大ワーカープロセス/キュー、`php_admin_value` ≒ プールごとの構成、別ユーザー ≒ アプリプールのID。そしてCPU・メモリの上限は、IISでもアプリプールの「リサイクル条件」や、Windowsのジョブオブジェクト／コンテナで仕切る——PHP-FPM＋cgroupsと同じ層の分かれ方

## ステップ8: PHPを2台にして振り分ける（ロードバランスとセッション）

PHP-FPMのコンテナを`php`・`php2`の2台にし、nginxの`upstream`でラウンドロビンに振り分けた（`fastcgi_pass`は複数の台に渡せる＝ステップ3のTCPの利点）。どの台が受けたかは`host.php`（`gethostname()`）とアクセスログの`$upstream_addr`で分かる。

### 分かったこと

- **ラウンドロビンは効く**: 20回叩くと10/10で両方の台に割れた
- **day16の「セッションは2台で共有できない」が、そのまま起きた**: `bbs.php`はCSRFトークンをセッションに持つ。セッションの保存先は既定で各台の`/tmp`（`session.save_handler=files`）。**フォームを表示した台にだけトークンが保存され、投稿はもう一方の台に振られる**ので、受けた台はそのトークンを知らず、毎回**403**（フォームの有効期限切れ/別サイト扱い）になった。ラウンドロビンがGETとPOSTを必ず振り分けるので、4回とも失敗
- **直し方1: スティッキー（`ip_hash`）**: `upstream`に`ip_hash`を足すと、同じ送信元は必ず同じ台に行く（10回とも同じ台）。フォームと投稿が同じ台に乗るので投稿は303で通る。手軽だが、台ごとに客が偏る・その台が落ちるとその人のセッションは消える・プロキシの裏で多数が同じIPに見えると偏る、という弱点がある
- **直し方2: セッションを共有の置き場所に出す（Redis）**: PHP-FPMにredis拡張を入れ、`session.save_handler=redis`・`session.save_path=tcp://redis:6379`にした。**ラウンドロビンのまま**（GETとPOSTが別の台でも）投稿が303で通り、同じCSRFトークンが`172.26.0.5`と`172.26.0.4`の両方で有効だった。Redisにセッションが1つだけでき、両台がそれを読む。これが本筋で、「状態をアプリのプロセスの外に出す（ステートレスにする）」という考え方。day13のBaaS（状態を外のサービスに持つ）、day16のmod_php・ASP.NETのインプロセスのセッションを外（SQL Server/Redis）に出す話とつながる
- **台が落ちた時**: `php2`を止めても、10回とも200（nginxが生存している`php`だけに振る）。nginxの既定`max_fails=1 fail_timeout=10s`で、失敗した台は10秒間よけられる。復帰すると自動でまた振られる
- **ファイルも同じ問題**: 今回はアップロード先を共有ボリュームにしているので両台から見えるが、**本当に別のマシンなら、片方の台に上げた画像はもう片方から見えない**。セッションと同じく、アップロードも共有の置き場所（NFS・S3などのオブジェクトストレージ）に出すのが筋。「プロセスの外に状態を出す」はセッション・ファイル・キャッシュすべてに効く

## ステップ9: nginxでキャッシュする（速くなる・漏れる）

`fastcgi_cache`で、PHPの結果をnginxに数秒だけ持つ（マイクロキャッシュ）。`X-Cache`に`HIT`/`MISS`を出して確かめた。

### 分かったこと

- **速くなる（キャッシュできるページなら）**: DB＋100msの重い一覧（`list_slow.php`、Cookieを出さない）で、キャッシュ無し**31 req/s**（1件32ms）→ 1秒マイクロキャッシュで**2007 req/s**（0.5ms）。**約65倍**。HITの間は「生成時刻」が止まる＝PHPを1回も呼んでいない。子2つで100msの処理が詰まる状態を、nginxが肩代わりして吸収する
- **掲示板（`bbs.php`）は、既定ではキャッシュされなかった**: `X-Cache`が常に`MISS`。理由は、`session_start()`が`Set-Cookie: PHPSESSID=...`を返すから。**nginxは`Set-Cookie`の付いた応答を既定でキャッシュしない**（利用者ごとに違うものだから、という安全装置）。「速くならない」のではなく「勝手にキャッシュして事故らないよう、nginxが断っている」
- **安全装置を外すと漏れる（事故の再現）**: `fastcgi_ignore_headers ... Set-Cookie`で`Set-Cookie`を無視させ、URLだけをキーに全部キャッシュすると——

  | | 受け取った`PHPSESSID` | 受け取ったCSRFトークン | X-Cache |
  |---|---|---|---|
  | Aさん（最初） | `1b7f...ca7d` | `230a4d...` | MISS |
  | Bさん（直後・Cookieなし） | **`1b7f...ca7d`（Aと同じ）** | **`230a4d...`（Aと同じ）** | HIT |

  **BがAのセッションIDとCSRFトークンを受け取ってしまう**。これは攻撃者が盗む「セッション乗っ取り」ではなく、**サーバー（nginx）の設定ミスで、1人分の応答を全員に配った**＝セッションの漏れ/取り違え（サーバー側のセッション管理の不備）。善良な利用者2人が普通にアクセスしただけで起き、結果として他人になりすませる状態になる。「速くしたい」の1行（`Set-Cookie`を無視）が、そのまま重大な情報漏れになる。day15・day16のXSS・SQLインジェクションと同じで、**本来1人のものを、仕組みが取り違えて他人に配る**事故
- **正しい設定**: `Set-Cookie`は無視しない（既定の保護を残す）＋**セッションCookieを持つ人・POSTはキャッシュを読まない/作らない**（`fastcgi_cache_bypass`・`fastcgi_no_cache`に`$cookie_PHPSESSID`とメソッドを渡す）。こうすると、`bbs.php`はAとBで別のセッション・別のCSRFになり（漏れない）、Cookieを出さない`list_slow.php`はちゃんとHITする（速いまま）。**「みんなに同じでよいページだけキャッシュし、1人ひとり違うページは必ず素通しする」**が原則
- ブラウザ向けのキャッシュ（静的ファイルの`Cache-Control`・`expires`）とは別物。こちらは**サーバー側（nginx）が1枚持って全員に配る**ので、「全員同じでよいか」の判断を誤ると全員に影響する

## ステップ10: 速さ

同じ`ab -n 2000 -c 10`で、3つのWebサーバー構成を並べた（day15のCGI・day14のGoは過去の記録から引用）。

### 1リクエストあたりの速さ（mean）

| ページ | nginx + PHP-FPM | Apache(event) + PHP-FPM | Apache + mod_php（day16） |
|---|---|---|---|
| 静的ファイル | 2.7 ms | （同系） | 2.7 ms |
| 最小のPHP（`hello.php`） | 2.3 ms | 2.6 ms | 2.5 ms |
| 掲示板（`bbs.php`。DB込み） | 4.8〜5.4 ms | 4.6〜4.8 ms | 4.7〜5.1 ms |

- 参考（過去の記録）: day15 CGIの掲示板 **29.9 ms**、day14 Go + PostgreSQL **2.1 ms**

### 分かったこと

- **1リクエストの速さは、Webサーバーの選択でほぼ変わらない**。掲示板は3構成とも4.6〜5.4 msで、差は測定のばらつきの範囲。**nginxにしたから速い、ではない**
- **「nginxのおかげか/PHPを別プロセスにしたおかげか」の切り分け**: Apache(event)+PHP-FPMを挟むと、nginx+PHP-FPMとも、Apache+mod_phpとも、ほぼ同じだった。つまり**per-requestの速さを決めているのはWebサーバーでもFastCGIの有無でもなく、PHPの実行とDBの往復**（掲示板の約5 msのうち、最小PHPの約2.3 msを引いた差がDB分）。day15のCGIだけが29.9 msと桁違いに遅いのは、リクエストごとのプロセス起動（これはステップ3で見たFastCGIの常駐で消えた）
- **ではnginxにする意味は何か**: 速さではなく、**同時接続・遅いクライアントへの強さ（ステップ5）と、静的ファイルをPHPの枠を使わず返すこと（ステップ2）**。「1本をどれだけ速く返すか」ではなく「たくさんの・遅い接続をどれだけ安くさばくか」で効く。per-requestのベンチ（`ab -c 10`）では、その差はそもそも出ない
- **OPcacheはFPMでも効く**: Web（FPM）経由で`opcache_enabled=true`（共有メモリ8.8 MB使用）。コンパイル結果を子の間で共有するのはmod_php（day16）と同じ。CLIでは既定オフ（`opcache.enable_cli=0`）なので、確認はWeb経由で行う
- **持続的なDB接続の頭打ち（day16の続き）**: day16では、mod_phpで持続的な接続を使うと「子150×接続150」で`max_connections`にすぐ届いた。PHP-FPMは`pm.max_children`が同時実行＝同時に開くDB接続の上限を直接決めるので、この数をDBの`max_connections`から逆算して設計できる（ステップ2・6・7の`pm.max_children`がそのまま効く）

## ステップ11: 止めずに入れ替える（デプロイ）

設定にバージョンの目印（`add_header X-Config`）を付け、処理中のリクエストがある最中に`nginx -s reload`した。

### nginxの`reload`（設定の入れ替え）

6秒かかるリクエストを走らせた最中に、設定をv1→v2にして`reload`した結果:

| | どうなったか |
|---|---|
| 処理中だったリクエスト | **切られず最後まで返った**（6秒後に200・**v1**の設定のまま）。古いworker（PID 23）が`is shutting down`で生き残り、このリクエストを返しきってから終了 |
| reload直後に来た新しいリクエスト | **v2**（新しい設定）。新しいworker（PID 43〜50）が受けた |
| 遅いリクエストが終わった後 | 古いworkerは消え、新しいworker（43〜50）だけが残った |

- `reload`は、masterが新しい設定で**新しいworkerを起動**し、**古いworkerは処理中のものを返しきってから終わる**（graceful）。だから**新しいリクエストは新しい設定、処理中のものは古い設定のまま最後まで**、と両立する。どちらのリクエストも落とさない。IISのオーバーラップリサイクル（新しい`w3wp`を立ててから古いのを落とす）と同じ考え方
- PHP-FPMも同じで、`kill -USR2`（master）で、古い子が今のリクエストを終えてから新しい子に替わる

### OPcacheと「古いコードが返り続ける」落とし穴

本番でよく使う`opcache.validate_timestamps=0`（ファイルが変わったかを毎回見に行かない＝速い）にして、`ver.php`を書き換えた:

| 設定 | ファイルを書き換えた直後 | 対処後 |
|---|---|---|
| `validate_timestamps=0`（本番向け・速い） | **古いまま**（`VERSION=1`） | `opcache_reset()`かFPMを`reload`で`VERSION=2`に |
| `validate_timestamps=1`（開発の既定） | すぐ反映（`VERSION=3`） | — |

- 速さのために「ファイルを見に行かない」設定にすると、**ファイルを置き換えてもOPcacheが古いコンパイル結果を使い続ける**。day16で見た「ファイルを置けば動く」（＝毎回ファイルを確かめる）が、速さのために崩れる。デプロイの最後に`opcache_reset()`かFPMの`reload`が要る
- 本番の定番は、リリースごとにフォルダを作り`current`のシンボリックリンクを張り替える形（Capistrano/Deployer）。このときOPcacheやパスのキャッシュ（`realpath_cache`）が**古いフォルダを指したまま**になる落とし穴があり、`fastcgi_param SCRIPT_FILENAME`を`$document_root`ではなく`$realpath_root`（シンボリックリンクを解決した実体のパス）で渡して避ける
- day16の「share-nothing（毎回まっさら）」のおかげで、PHPはアプリの状態の引き継ぎを気にせず入れ替えられる（ステップ8でセッションを外に出したのも効く）。入れ替えで気をつけるのは、状態ではなく**コードのキャッシュ（OPcache）**の方

## ステップ12: WordPressを載せる

WordPress（`wordpress:php8.4-fpm`＝WPコア＋PHP-FPM）を、このLEMPのnginxの後ろに置き、MySQLにWP用のDB・ユーザーを作ってインストールした（掲示板とは別構成。記録は`wordpress/`に）。

### 分かったこと

- **載る**: nginx → PHP-FPM(WP) → MySQLで、5分インストールが通り、既定の投稿3件が表示された。アプリがPHPなら、掲示板と同じ構成にそのまま乗る
- **パーマリンク（きれいなURL）が404になる**: 設定を「投稿名」（`/%postname%/`）にすると、`/hello-world/`が**404**。WordPressはApache用に`.htaccess`を自動で書く（下記）が、**nginxは`.htaccess`を読まない**ので、実在しない`/hello-world/`をどこにも振れない（ステップ4で見たのと同じ）。`?p=1`の旧URLは動く（index.phpが直接受けるから）

  ```apache
  # WPが書く .htaccess（Apache用。nginxでは無視される）
  RewriteCond %{REQUEST_FILENAME} !-f
  RewriteCond %{REQUEST_FILENAME} !-d
  RewriteRule . /index.php [L]
  ```
- **`try_files`で直る**: nginxに`location / { try_files $uri $uri/ /index.php?$args; }`を書くと、`/hello-world/`が200になり、記事名のページが出た。`.htaccess`の「実在するファイル/ディレクトリ以外はindex.phpへ」を、そのまま書き直したもの（ステップ4のきれいなURLと同じ）。**WordPressのnginx対応＝この1行**が要点。`.htaccess`頼みのプラグイン（キャッシュ・セキュリティ系）も同じく効かず、nginx側に書き直しが要る
- **ログインの総当たりを`limit_req`で絞る**: `limit_req_zone ... rate=5r/m`（1分5回）＋`location = /wp-login.php { limit_req ... burst=2 nodelay; }`。`wp-login.php`を10連打すると、最初の3回（burst2＋1）は200で、4回目から**503**で絞られた。`wp-login.php`はWordPressへの総当たりの定番の入口なので、アプリに手を入れずnginxの前段で抑えられる（day16のApacheの総当たり対策の話の続き）

## ステップ13: Linuxに積み上げる（day16との差だけ）

day16ステップ12と同じsystemd入りUbuntu（26.04）に、`apt`で`nginx php-fpm php-mysql mariadb-server`を入れた（`linux/Dockerfile`）。LAMPとの差だけを見る。

### day16（LAMP 1台）との差

| | day16（Apache + mod_php） | day17（nginx + PHP-FPM） |
|---|---|---|
| 入れるパッケージ | `apache2 libapache2-mod-php` | `nginx php-fpm`（PHPは独立サービス） |
| PHPの動き方 | Apacheに組み込み（1プロセス） | **別のsystemdサービス**`php8.5-fpm.service`（`systemctl is-active`で`nginx php8.5-fpm mariadb`が3つともactive） |
| つなぎ先 | （Apache内部） | **Unixソケット**`/run/php/php8.5-fpm.sock` |
| `php.ini`の置き場所 | `apache2/`・`cli/`の2つ | **`fpm/`・`cli/`**の2つ（SAPIごと。ステップ1の公式イメージは1つだった） |
| サイトの有効化 | `a2ensite`がシンボリックリンクを作る | **`a2ensite`に当たるコマンドはなく、`sites-available`→`sites-enabled`のシンボリックリンクを自分で張る** |

### 分かったこと

- **3つが別々のsystemdサービスとして同居**し、それぞれ独立に起動・再起動できる（day16はApacheの中にPHPがいたので2サービス＝apache2・mariadb）。「Webサーバーとアプリの実行を分ける」が、1台の中でもサービスの分かれ方に出る
- **Ubuntuには、PHP用のnginx設定のひな形が用意されている**: `sites-available/default`にコメントアウトで`fastcgi_pass unix:/run/php/php*-fpm.sock`の例があり、`snippets/fastcgi-php.conf`に`try_files $fastcgi_script_name =404`・`fastcgi_split_path_info`・`SCRIPT_FILENAME`（`fastcgi.conf`経由）がまとまっている。**ステップ3・4で手で書いたものが、Ubuntuでは`include snippets/fastcgi-php.conf`の1行で揃う**（pathinfoの処理も入っている）
- **`php-fpm`メタパッケージは最小限**: `mb_check_encoding`で落ちた（`php-mbstring`が入っていない）。公式の`php:8.5-fpm`イメージには入っていた拡張が、Ubuntuの`php-fpm`単体では付かず、`php-mysql`・`php-mbstring`のように要るものを足す。「イメージに最初から入っている」と「aptで1つずつ足す」の違い
- **接続先の環境変数は、プールに書く**: Composeでは`environment:`で渡したDBの接続先を、1台構成では`pool.d/www.conf`に`env[DB_HOST]=localhost`…と書いた（`clear_env=no`。ステップ1で見た`clear_env`がここで効く）。DBは同じ1台なので`localhost`、MariaDBユーザーも`'bbs_app'@'localhost'`
- **イメージは545 MB**（day16のLAMP 1台は558 MB、Composeはweb 535＋db 954 MB）。`apt upgrade`でnginx・MariaDB・PHPがまとめて上がるのはLAMPと同じ。1台に全部（レンタルサーバー/VPSの形）か、層ごとにコンテナ（day5〜6）か、の違いもday16と同じ

## ステップ14: まとめ

### day15（CGI）→ day16（LAMP）→ day17（LEMP）で変わったこと

| | day15 CGI | day16 LAMP（Apache+mod_php） | day17 LEMP（nginx+PHP-FPM） |
|---|---|---|---|
| PHPの居場所 | リクエストごとに起動 | Webサーバー（Apache）の中 | **独立したプロセス（FPM）** |
| Webサーバーとアプリ | 一体 | 一体（mod_php） | **分離**（nginxはFastCGIで渡すだけ） |
| 同時処理の単位 | プロセス（毎回起動） | 子プロセス（1接続1子・prefork） | **接続はnginxのイベントループ／実行はFPMの子** |
| 掲示板の速さ | 29.9 ms | 4.7〜5.1 ms | 4.6〜5.4 ms（mod_phpとほぼ同じ） |
| `.htaccess` | （Apache） | 効く | **効かない**（nginx設定に書き直す） |

### LEMPで楽になったもの・新しい落とし穴

| | 楽になった | 新しい落とし穴 |
|---|---|---|
| 同時接続・遅い客 | nginxのイベントループで安くさばく（遅い接続はFPMに届かない） | — |
| 静的ファイル | PHPの枠を使わずnginxが返す | — |
| スケール | FPMを別マシンにでき、ロードバランスできる | **セッション・アップロードが2台で共有できない**→外（Redis/オブジェクトストレージ）に出す |
| 設定 | 役割が分かれて見通しがよい | **`.htaccess`の守りが黙って外れる**（Webシェル・pathinfo）。`location`の優先順位 |
| 速さ | キャッシュ（`fastcgi_cache`）で桁違い | **Set-Cookieページを誤ってキャッシュすると、セッションが他人に配られる** |
| 詰まり | 状態ページ・slowlogで見える | 502（つなげない）と504（遅い）の読み分けが要る |
| 入れ替え | graceful reloadで無停止 | **OPcache `validate_timestamps=0`で古いコードが残る**（reset/reloadが要る） |

### per-requestの速さはWebサーバーで決まらない

nginx+FPM・Apache(event)+FPM・Apache+mod_phpの3つで、掲示板はほぼ同じ（約5 ms）だった。速さを決めるのは**PHPの実行とDBの往復**で、Webサーバーの選択ではない。CGIだけが29.9 msと遅いのは、リクエストごとのプロセス起動（FastCGIの常駐で消えた分）。

### 今もApacheが残り、nginxが増えた理由

- **Apacheが残る**: `.htaccess`でディレクトリごとに設定でき、レンタルサーバーで客に権限を渡しやすい。WordPressなど`.htaccess`前提の資産が膨大。mod_phpで十分な小〜中規模が多い
- **nginxが増えた**: 2000年代後半、常時接続・モバイルで「開いているだけ・遅い」接続が増え、1接続1プロセスのpreforkが頭打ちに。nginxのイベントループが「同時接続は多いが1本は軽い」世界に合った。静的配信・リバースプロキシ・ロードバランサとしても使える（day3・day6で前段に置いたのと同じ役目）

### 次の時代へ

LEMPは「PHPをWebサーバーから切り離し、別プロセス（FPM）にした」段。この「アプリを独立した常駐プロセスにし、Webサーバーは前段に置く」形は、次のMVCフレームワーク（Rails・Django・Laravel）や、day14のGo・MEAN/MERNのNode.jsでも同じ（アプリが常駐し、nginxが前に立つ）。day17で切り分けた「nginx＝前段の振り分け／FPM＝アプリの実行」の分業が、以降のスタックの共通の土台になる。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| nginx + PHP-FPMは、Apache + mod_phpと比べて、1リクエストの速さは変わるのか。それとも同時接続が多い時にだけ差が出るのか | per-requestはほぼ同じ（掲示板で約5 ms）。差は同時接続・遅いクライアントで出る（ステップ5・10） |
| 速くなったとしたら、それはnginxのおかげか、PHPを別プロセスにしたおかげか（Apache + PHP-FPMとの比較） | どちらでもない。Apache(event)+FPMも同じで、per-requestはPHP実行＋DB往復で決まる（ステップ10） |
| 何もしない接続・遅いクライアントが多い時、preforkとnginxで、子の数・メモリ・ほかの人の待ち時間はどう違うか | Apacheは子が埋まり通常リクエストが10秒タイムアウト。nginxはworker8・FPMの子2のまま数ms（遅い接続はFPMに届かない。ステップ5） |
| FastCGIは、day15のCGIと何が同じで、何が違うのか | 同じ＝環境変数と本文を渡し出力を受け取る形。違う＝プロセスを常駐させ、ソケット越しに何度も頼める（ステップ3） |
| `.htaccess` がなくなると、day16の守りはどこで黙って外れるか。nginxの設定でどう書き直すか | uploadsのPHP実行停止が外れてWebシェル復活。`location`の正規表現の順＋`try_files $uri =404`で書き直す（ステップ4） |
| PHP-FPMの子が全部埋まった時、利用者には何が見え、運用者はどこで気づけるか（502・504・状態ページ・slowlog） | 遅いと504・つなげないと502。運用者は状態ページ（listen queue・max children reached）とslowlogで気づく（ステップ6） |
| プールを分けると、1台に同居するアプリをどこまで分けられるか | 処理枠・ユーザー・open_basedir・1リクエストのメモリ上限は分離。CPU・ホストのRAM総量は分けられず、コンテナ(cgroups)の仕事（ステップ7） |
| PHPを2台にすると、何が壊れるか（セッション・アップロードしたファイル）。どう直すのが筋がよいか | セッションが台ごとで毎回403。ip_hashか、Redisへ外出し（本筋）。アップロードも共有ストレージへ（ステップ8） |
| nginxのキャッシュはどれだけ速くなり、何をキャッシュすると漏れるか | 重い一覧で約65倍。Set-Cookieページを誤ってキャッシュすると他人にセッションID・CSRFが配られる。Cookie持ち/POSTはbypass（ステップ9） |
| リクエストを流したまま設定やコードを入れ替えると、失敗するリクエストは出るか。OPcacheを速くする設定で、何が起きるか | reloadは無停止（処理中は旧worker・新規は新設定）。`validate_timestamps=0`だと古いコードが残り、reset/reloadが要る（ステップ11） |
| WordPressのような `.htaccess` 前提のアプリを、nginxに載せる時に何が要るか | パーマリンクが404→`try_files $uri $uri/ /index.php?$args`の1行。総当たりは`limit_req`で絞る（ステップ12） |

## 後片付け

- 手元のCompose（`day17`）は`docker compose stop`で止めた（データのボリュームは残す。消すなら`docker compose down -v`）。day16も止めた
- 実験で使った別構成（ロードバランス2台・Redis・キャッシュ・Apache+FPM・1台積み上げ・WordPress）は、確認後すべて撤去した（コンテナ・ボリューム・WP用DB/ユーザー）
- 記録として残したもの: `public/`の実験ページ（`info.php`・`env.php`・`envcheck.php`・`host.php`・`hello.php`・`list_slow.php`・`whoami.php`・`static.html`・`appB/`）、`nginx/default.conf`（ステップ4の守り入り）、`linux/Dockerfile`（ステップ13）、`wordpress/`（ステップ12のnginx設定とcompose）
