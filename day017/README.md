# day17: LEMP（Linux + nginx + MySQL + PHP-FPM）の掲示板

Webスタックの変遷の3つ目（2000年代後半〜）。day16のLAMPと同じ掲示板（`bbs.php`）を、Webサーバーとの組み合わせだけ替えて動かす。**Apache + mod_php（PHPがWebサーバーのプロセスの中）** を、**nginx + PHP-FPM（Webサーバーと、PHPを実行するプロセスを分ける）** にする。アプリのコードとMySQLはそのままにして、Webサーバーと実行のしかたを替えると、何が速くなり、何が設定し直しになり、何が新しい落とし穴になるかを見る。

## ステータス

進行中（2026-10-15〜）。じっくり進めるので、2日以上に分けてもよい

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

## 確かめたいこと（着手前に書いたもの）

| 確かめたいこと | 結果 |
|---|---|
| nginx + PHP-FPMは、Apache + mod_phpと比べて、1リクエストの速さは変わるのか。それとも同時接続が多い時にだけ差が出るのか | |
| 速くなったとしたら、それはnginxのおかげか、PHPを別プロセスにしたおかげか（Apache + PHP-FPMとの比較） | |
| 何もしない接続・遅いクライアントが多い時、preforkとnginxで、子の数・メモリ・ほかの人の待ち時間はどう違うか | |
| FastCGIは、day15のCGIと何が同じで、何が違うのか | |
| `.htaccess` がなくなると、day16の守りはどこで黙って外れるか。nginxの設定でどう書き直すか | |
| PHP-FPMの子が全部埋まった時、利用者には何が見え、運用者はどこで気づけるか（502・504・状態ページ・slowlog） | |
| プールを分けると、1台に同居するアプリをどこまで分けられるか | |
| PHPを2台にすると、何が壊れるか（セッション・アップロードしたファイル）。どう直すのが筋がよいか | |
| nginxのキャッシュはどれだけ速くなり、何をキャッシュすると漏れるか | |
| リクエストを流したまま設定やコードを入れ替えると、失敗するリクエストは出るか。OPcacheを速くする設定で、何が起きるか | |
| WordPressのような `.htaccess` 前提のアプリを、nginxに載せる時に何が要るか | |
