# day16: LAMP（Linux + Apache + MySQL + PHP）の掲示板

Webスタックの変遷の2つ目（2000年代）。day15のCGIと同じ1ページの掲示板（投稿フォーム・新しい順の一覧・削除キー）を、PHP（`mod_php`）とMySQLで作り直す。day15で「道具がなくて自分で書いたもの」（プロセスの起動・リクエストの読み方・ファイルのロックとID・CSRF対策の置き場所・削除キーのハッシュ）が、LAMPでは何に置き換わり、代わりに何が新しく難しくなったか（SQLインジェクション・セッション・DBの文字コードと権限）を見る。

## ステータス

進行中（2026-10-14〜）。じっくり進めるので、2日以上に分けてもよい

## 位置づけ

- **PHPはApacheのプロセスの中で動かす**（`mod_php`。Apache 2.0 Handler）。day15の `mod_cgid` が1リクエストごとにPerlを起動していたのに対し、PHPのインタープリターはApacheのプロセスに読み込まれたまま残る。そのため、ApacheのMPMは prefork（1プロセス1リクエスト）になる。nginx + PHP-FPM（プロセスを分ける形）は次のLEMPに回す
- **保存先はMySQL**。day15のテキストファイルで自分で書いた、IDの発行・同時の書き込み・削除を、DBに任せる。day14のPostgreSQLとの違い（文字コードの `utf8` と `utf8mb4`、照合順序、`AUTO_INCREMENT`）も見る
- **書き方は当時の素のPHP**（フレームワークなし）。HTMLの中に `<?php ... ?>` を埋め込む形で作り、その書き方の楽さと危うさを見る。古い書き方（`mysql_*` 関数・`magic_quotes`）は今のPHPから消えているので、動かせないものは「なぜ消えたか」を調べるだけにする
- **画面は day15 と同じ**: サーバーで組み立てたHTMLを返す。削除キーも残す。day15の `ab` の数字（CGI 30.5 ms・Go 2.1 ms）とそのまま比べられるようにする
- Docker Composeで手元だけ（`127.0.0.1`）。LAMPの「L」（1台のLinuxに `apt` で積み上げる形）は、ステップ12で別に試す
- WordPressは扱わない（アイデアメモの「ブログ・メディア運営」で、このLAMPの上に載せる）
- **各ステップに、コードリーディングと設定値の解説を入れる**（day15のステップ3の後に挟んだコードリーディングを、毎回のやり方にする）。書いたコードは、1つのリクエストが通る道筋で読み、問いを考えてから答え合わせをする。設定ファイル（`php.ini`・Apacheの設定・`my.cnf`）は、変えた値だけでなく、既定値と、その値が何を守っているか・変えると何が起きるかを書く。各ステップの「読むもの」に挙げる

## 進め方（案）

13のステップに分ける。1日で終わらせず、区切りのよいところ（ステップ7の後・ステップ10の後など）で日をまたいでよい。ステップ9（アップロード）が重くなったら、別のdayに切り出す。

1. **準備（PHPの動き方）**: 公式の `php:*-apache` イメージで `phpinfo()` を出し、Server API・MPM・読み込まれた拡張・`php.ini` の場所を見る。day15の `env.cgi` と同じことをPHPでやり、リクエストが `$_GET`・`$_POST`・`$_SERVER` にあらかじめ分けて入っていること、**何回叩いてもPIDが使い回される**こと（プロセスが残る。詳しくはステップ5）を確かめる。ヘッダーの送り方（`header()`、出力の後に呼ぶと怒られる理由）も見る
   - 読むもの: `phpinfo()` の出力の主な項目、イメージに入っている `php.ini-development` と `php.ini-production` の違い（`display_errors`・`error_reporting`・`memory_limit`・`max_execution_time`・`post_max_size`・`upload_max_filesize`）、Apacheの設定の中で `.php` をPHPに渡している行（`AddHandler` / `SetHandler`）と、preforkの設定（`StartServers`・`MaxRequestWorkers`・`MaxConnectionsPerChild`）
2. **MySQLの準備**: テーブルを作る。アプリ用のユーザーを作り、`root` ではなく、掲示板のデータベースだけに必要な権限（`SELECT`・`INSERT`・`DELETE`）を `GRANT` する（day13のDBロールとつながる）。テーブルを作り変える権限（`CREATE`・`ALTER`・`INDEX`）は、アプリのユーザーには渡さない。文字コード（MySQLの `utf8` は3バイトまでで絵文字が入らない。`utf8mb4` にする）と照合順序（`utf8mb4_0900_ai_ci` では「ハハ」と「パパ」が等しくなるか。day15で話した `Japanese_CI_AS` とつながる）を実際に入れて確かめる
   - 読むもの: `CREATE TABLE` の各列の型と `ENGINE=InnoDB`、`my.cnf` の文字コードの設定（`character_set_server`・`collation_server`）と、接続ごとの文字コード（`SHOW VARIABLES LIKE 'character_set%'`。どこか1つが食い違うと文字化けする）、`GRANT` の書き方と `SHOW GRANTS`、`mysql.user` の中身
3. **読む**: 一覧を、HTMLの中に `<?php foreach ... ?>` を埋め込んで出す。PDOでつなぎ、`htmlspecialchars` でエスケープする（day15で自分で書いた `escape_html` と比べる）。改行の `nl2br` とエスケープの順番
   - 読むもの: PDOの接続（DSNの `charset=utf8mb4`、`PDO::ATTR_ERRMODE`・`PDO::ATTR_EMULATE_PREPARES` の意味）、`htmlspecialchars` の引数（`ENT_QUOTES`・文字コード。既定値がPHPのバージョンで変わった経緯）、`<?php ?>` と `<?= ?>` の違い。day15の `bbs.cgi` の同じ部分と並べて読む
4. **書く**: `$_POST` で投稿を受け、検証し（`mb_strlen` で文字数を数える）、`INSERT` して303でリダイレクトする（Post/Redirect/Get）。IDは `AUTO_INCREMENT` に任せる。day15の `parse_form`・`flock`・IDを振る処理がどこへ消えたかを数える
   - 読むもの: 投稿から303を返すまでの道筋。`$_POST` はいつ誰が作っているか（PHPが本文を読んで分けている。`post_max_size` を超えるとどうなるか）、`lastInsertId`、`header('Location: ...')` の後に `exit` を書く理由
5. **いつ何が起きるか（サーバーの起動・プロセス・リクエスト）**: 普段は意識しない「何が、いつ作られて、いつ捨てられるか」を、3つの層に分けて確かめる
   - **サーバーの起動時（1回）**: Apacheの親プロセスが設定を読み、`mod_php` を読み込み、PHPが `php.ini` を読んで拡張を初期化する（PHPの中の言葉ではMINIT）。親は `root` で動き、80番ポートを開いてから、子は `www-data` で動く。`php.ini` を書き換えても、Apacheを再起動（`apachectl graceful`）するまで効かないことを確かめる
   - **子プロセスの起動時（子ごとに1回）**: 親が `fork` して子を作る。子は親の読んだ設定と、OPcacheの共有メモリを引き継ぐ。`MaxConnectionsPerChild` を小さくして、子が決まった回数で作り直されることをPIDで見る（PHPの拡張やコードのメモリリークを、プロセスごと捨てて片付ける仕組み）。持続的な接続（`PDO::ATTR_PERSISTENT`）は子ごとに残ることを、`SELECT CONNECTION_ID()` とPIDの組み合わせで確かめる
   - **リクエストごと**: `$_GET` などを作り（RINIT）、スクリプトを読んでコンパイルし（OPcacheがあれば使い回す）、実行し、終わったら変数・普通のDB接続・開いたファイルを全部捨て、セッションを書き戻す（RSHUTDOWN）。グローバル変数・`static` 変数に数を足していくカウンターが、毎回0に戻ることを確かめる（share-nothing）。プロセスをまたいで残したい時の置き場所（APCuの共有メモリ・セッションファイル・DB）と、それぞれがいつ消えるか（再起動・ブラウザを閉じる・消さない限り残る）を比べる
   - **ほかのスタックと並べる**: day15のCGIは3つの層が全部リクエストごと。day14のGoは、起動時に1回だけ準備し（`init`・`main` で接続プールを作る）、リクエストはゴルーチンで処理し、グローバル変数をすべてのリクエストで共有する（だから同時に書くとデータ競合が起きる。PHPでは起きない）。表にまとめる
   - 読むもの: `ps` で見た親子のプロセスの木とユーザー、Apacheの `mpm_prefork` の設定を1つずつ、`register_shutdown_function` が呼ばれる順番、APCuの設定（`apc.shm_size`・`apc.enable_cli`）
6. **ページングとインデックス**: day15は、表示のたびにファイルを全部読んでいた。投稿を10万件入れ、`LIMIT`/`OFFSET` でページを分ける。`EXPLAIN` で、インデックスがない時（全件を読んで並べ替える）とある時（インデックスを順にたどる）の違いを見て、スロークエリのログに何が残るかを確かめる。深いページ（`OFFSET 99990`）が遅い理由と、「前のページの最後のID」から続きを読む方法（キーセットページング）も比べる
   - 読むもの: `EXPLAIN` の各列（`type`・`key`・`rows`・`Extra` の `Using filesort`）、インデックスの作り方と、InnoDBが主キーの順にデータを並べていること（クラスタインデックス）、スロークエリのログの設定（`slow_query_log`・`long_query_time`・`log_queries_not_using_indexes`）
7. **ストレージエンジンとトランザクション**: MySQL 5.5（2010年）より前の既定のエンジンはMyISAMで、トランザクションも行のロックもなかった。削除を「削除の記録のテーブルに書く → 投稿を消す」の2つの操作にし、間で失敗させる。InnoDBでは `ROLLBACK` で両方なかったことになるが、MyISAMでは片方だけ残ることを確かめる。長い読み取りの間に投稿すると、MyISAMはテーブル全体のロックで待たされることも見る。当時のLAMPのDBが、day14のPostgreSQLと比べてどこまでDBの役目を果たしていたかを考える
   - 読むもの: `SHOW ENGINES`、`SHOW TABLE STATUS`、`autocommit` の既定値と、PDOの `beginTransaction`・`commit`・`rollBack`、分離レベル（`transaction_isolation`。MySQLの既定はREPEATABLE READ、PostgreSQLはREAD COMMITTED）
8. **壊す・守る**:
   - **SQLインジェクション**: SQLを文字列のつなぎ合わせで作った版を用意し、削除キーの確認をすり抜ける・ほかの投稿を全部消す・`UNION` でほかのテーブルを読む、を試す。`mysqli_real_escape_string`（エスケープ）と、プリペアドステートメント（値をSQLと別に送る）で直す。当時のPHPで多かった理由（`mysql_query` と `magic_quotes` の歴史）を調べる
   - **XSS**: `htmlspecialchars` を1か所忘れるとどうなるか（day15と同じ）。テンプレートの中に直接書く形で、忘れやすさは変わったか
   - **CSRF**: day15では状態を持てず、Originヘッダーで断った。今回は `$_SESSION` にCSRFトークンを入れ、フォームに埋めて確かめる。セッションIDのCookie（`PHPSESSID`）と、サーバー側のセッションファイルの中身を見る。Cookieの属性（`HttpOnly`・`SameSite`）とセッション固定化（`session_regenerate_id`）
   - **削除キー**: `password_hash` / `password_verify`。day15では、DESの `crypt` を避けてSHA-512の `crypt` を自分で選んだ。言語の標準に正しいやり方が入っていると何が変わるか
   - **同時に投稿する**: day15と同じ100件の同時投稿で、ロックを書かなくてもIDが重ならないことを確かめる
   - **エラーの見せ方**: `display_errors` がオンのまま公開すると、DBのエラーでパスやSQLが画面に出る。本番の設定（ログにだけ書く）にする
   - 読むもの: 攻撃が通ったSQLを、MySQLの一般ログ（`general_log`）で実際に送られた形のまま見る。プリペアドステートメントで、SQLと値が別々に送られていることもログで確かめる。セッションの設定（`session.cookie_httponly`・`session.cookie_samesite`・`session.use_strict_mode`・`session.save_path`）、`password_hash` の出力の形（`$2y$10$...` の各部分）
9. **ファイルのアップロード**: 投稿に画像を1枚付けられるようにする。拡張子だけで判定すると、画像のふりをした `.php` を上げられ、そのURLを開くとサーバーでコードが動く（Webシェル。LAMPの代表的な事故のもう1つ）ことを確かめる。中身で判定する（`finfo`）・ファイル名をサーバーで付け直す・置き場所をドキュメントルートの外にするか、置き場所ではPHPを動かさない設定にする、で直す。大きなファイル・多くのファイルを送った時に、どの設定で止まるかも見る
   - 読むもの: `$_FILES` の中身と、一時ファイルがいつ消えるか（リクエストの終わり。ステップ5）、`move_uploaded_file` が普通の `rename` と違う点、`upload_max_filesize`・`post_max_size`・`max_file_uploads`・`LimitRequestBody` の関係、マルチパート（`multipart/form-data`）の本文の形（day15のフォームの本文と比べる）
10. **速さ**: day15と同じ `ab` で、静的ファイル・`mod_php` の最小のページ・掲示板・day15のCGI・day14のGoを比べる。OPcache（コンパイル済みのコードの使い回し）のオン・オフ、DBに毎回つなぎ直す時と持続的な接続（ステップ5）の時で、どれだけ変わるか。preforkのプロセス数（`MaxRequestWorkers`）とメモリを見て、同時接続が増えると何が足りなくなるか（次のLEMPにつながる）
    - 読むもの: OPcacheの設定（`opcache.enable`・`opcache.memory_consumption`・`opcache.validate_timestamps`・`opcache.revalidate_freq`。ファイルを書き換えても反映されない時がある理由）、MySQLの `max_connections` と、持続的な接続でプロセスの数だけ接続が残ること、`ab` の出力の読み方（day15の復習）
11. **レンタルサーバーの世界**: 当時のLAMPが広まった理由を、仕組みとして確かめる
    - `.htaccess`（ディレクトリごとに置ける設定。管理者でなくても書ける）と `mod_rewrite`（`bbs.php?id=3` を `/posts/3` にする）
    - ファイルを置けばすぐ動く（ビルドもデプロイもない。FTPでアップロードしていた時代）
    - 1台のApacheに大勢が同居する時の分け方（`open_basedir`・suEXEC）と、その危うさ
    - DBの管理（phpMyAdmin）とバックアップ（`mysqldump`）
    - 読むもの: `.htaccess` を効かせる `AllowOverride` と、その値が速さと安全に与える影響（リクエストのたびに、すべての親ディレクトリの `.htaccess` を探して読む。ステップ5の3つの層のどこにあたるか）、`RewriteRule` の書き方と、`RewriteCond` で既存のファイルを除く定番の形
12. **Linuxに積み上げる**: Ubuntuのコンテナ（またはVM）に、`apt` でApache・MySQL・PHPを1つずつ入れ、Composeで層ごとに別のコンテナにした形と比べる。設定ファイルの置き場所（`/etc/apache2/sites-available`・`a2enmod`）、サービスの起動（day9のsystemd・journald）、パッケージの更新で何が一緒に上がるか
    - 読むもの: Ubuntuの設定ファイルの分け方（`apache2.conf`・`conf-available`・`mods-available`・`sites-available` と、`a2enmod`・`a2ensite` が作るシンボリックリンク）、Ubuntuの `php.ini` が Apache用とCLI用で別にある理由、`mysql_secure_installation` が何を変えるか
13. **まとめ**: day15（CGI）・day14（Go + PostgreSQL）と並べて、LAMPで楽になったもの・新しく増えた危うさの一覧。今もLAMPが多く残っている理由

## ステップ1: 準備（PHPの動き方）（2026-10-14）

`php/Dockerfile`: 公式の `php:8.5-apache`（PHP 8.5.11・Apache 2.4.68、Debian trixie）。`compose.yaml` で `public/` をドキュメントルート（`/var/www/html`）にマウントし、`http://localhost:8081/` で開く（day15のCGIは8080のまま残し、ステップ10で並べる）。

### PHPはApacheのプロセスの中にいる

- `info.php`（`phpinfo()`）: **Server API は `Apache 2.0 Handler`**（mod_php）。`apache2ctl -V` の **MPMは `prefork`**
- `.php` をPHPに渡しているのは2か所。`mods-enabled/php.load` の `LoadModule php_module .../libphp.so`（PHPのインタープリターそのものを、Apacheの中に共有ライブラリとして読み込む）と、`conf-enabled/docker-php.conf` の `<FilesMatch \.php$> SetHandler application/x-httpd-php`（`.php` で終わるファイルは、送り返さずにPHPに実行させる）。day15の `ScriptAlias`（このディレクトリのファイルは、別のプロセスとして起動する）と比べると、「起動する」のではなく「自分の中で実行する」
- 同じ `docker-php.conf` に `AllowOverride All` があり、`.htaccess` で何でも上書きできる設定になっている（ステップ11）

### リクエストは、あらかじめ分けて渡される

`env.php`（day15の `env.cgi` と同じことをPHPで）に、`?q=%E3%81%93%E3%82%93&a[]=1&a[]=2` と本文 `name=太郎&body=hello+world&x=%26` をPOSTした。

- `$_GET['q']` は `こん`、`$_POST['body']` は `hello world`、`$_POST['x']` は `&`。**`&` と `=` で分ける・`+` を空白に・`%XX` を戻す**、というday15の `parse_form` がやっていたことは、スクリプトが動く前にPHPが済ませている。`a[]=1&a[]=2` は配列になる（PHP独自の決まり）
- 元の本文は `php://input` で読める。`$_SERVER` にはday15と同じCGIのメタ変数（`GATEWAY_INTERFACE=CGI/1.1`・`CONTENT_LENGTH`・`HTTP_USER_AGENT` など）が並ぶ。PHPは、CGIの時代の名前をそのまま受け継いでいる

### プロセスは使い回される

- `env.php` を30回叩くと、**PID 17〜21 の5つが、6回ずつ**受けた。day15では叩くたびにPIDが増えた（95 → 96 → 97）
- `ps`: PID 1 が `root` の親（`apache2 -DFOREGROUND`）、17〜21 が `www-data` の子。子は起動したまま、次のリクエストを待っている。1つの子のメモリ（RSS）は約17 MB
- preforkの設定（`mods-enabled/mpm_prefork.conf`）:

| 設定 | 値 | 意味 |
|---|---|---|
| `StartServers` | 5 | 起動した時に作る子の数。30回が5つに分かれたのはこのため |
| `MinSpareServers` / `MaxSpareServers` | 5 / 10 | 暇な子をこの範囲に保つ。足りなければ増やし、多すぎれば減らす |
| `MaxRequestWorkers` | 150 | 子の数の上限 = 同時に処理できるリクエストの上限（1つの子は1度に1リクエスト）。超えた分は待たされる |
| `MaxConnectionsPerChild` | 0 | 1つの子が何接続を受けたら作り直すか。0は無制限（ステップ5で小さくする） |

### php.ini がない

- `php --ini` は `Loaded Configuration File: (none)`。公式イメージは、`php.ini-development` と `php.ini-production` を置いているだけで、どちらも使っていない。**何も置かないと、PHPに組み込みの既定値で動く**（`display_errors` はオン、`log_errors` はオフ、`output_buffering` は0）
- 2つのファイルの違いは、エラーの見せ方（`display_errors`・`display_startup_errors`・`error_reporting`・例外のトレースに引数を出すか `zend.exception_ignore_args`）と、`zend.assertions` くらい。`output_buffering = 4096`・`max_execution_time = 30`・`memory_limit = 128M`・`post_max_size = 8M`・`upload_max_filesize = 2M` は両方で同じ
- `expose_php = On`（両方とも）なので、レスポンスに `X-Powered-By: PHP/8.5.11` が付く。`Server: Apache/2.4.68 (Debian)` と合わせて、使っているものの版が外から分かる（ステップ8）
- `max_execution_time` は、`php -r` で見ると0、Apacheの中では30。コマンドライン（CLI）では時間の制限をかけない決まりになっている。**同じPHPでも、どこから動かすか（SAPI）で効く値が違う**
- OPcacheは、PHP 8.5 から常に組み込みになり、何もしなくても有効（`opcache.enable = 1`）。子プロセスが違っても `cached scripts` は同じ数で、コンパイルしたコードを子の間で共有している（ステップ5・10）
- Dockerfileで `php.ini-development` を `php.ini` にコピーし、開発中はこれを使うことにした（ステップ8で production にする）

### 出力の後の `header()`

`headers.php`: 本文を1行 `echo` した後に `header('X-Day16: late')` を呼ぶ。

- `php.ini` がない時（`output_buffering = 0`）: ヘッダーは付かず、本文の中に `Warning: Cannot modify header information - headers already sent by (output started at /var/www/html/headers.php:3)` が出た。HTTPのレスポンスは「ヘッダー → 空行 → 本文」の順なので、本文を1バイトでもApacheに渡した時点で、ヘッダーはもう送られている（day15で `print` の順番を自分で守っていたのと同じ）。**警告に、サーバーの中のファイルのパスが出ている**（`display_errors` がオンのため）
- `output_buffering = 4096`（`public/buffered/.htaccess` の `php_value` で、そのディレクトリだけ変えた。php.ini-development / production の値）: 同じコードで `X-Day16: late` が付いた。PHPは、4096バイトまで本文を自分の中に溜めてから送るので、その間はヘッダーを足せる。**書いたコードは同じでも、設定で動きが変わる**。溜める量を超える大きなページでは、また失敗する

## 確かめたいこと（着手前に書いたもの）

| 確かめたいこと | 結果 |
|---|---|
| `mod_php` はCGIと比べて、どこが速くなるのか（プロセスの起動・読み込み・コンパイルのどれが消えるか） | |
| DBに任せると、day15で自分で書いたもの（ロック・ID・削除の書き直し）は、どのくらい消えるか | |
| SQLインジェクションは、なぜ当時のPHPで多かったのか。プリペアドステートメントは何を分けているのか | |
| セッションで状態を持てるようになると、何が解決し、何が新しく必要になるか（セッションの置き場所・Cookieの属性・固定化） | |
| HTMLの中にコードを埋め込む書き方は、CGIの `print` と比べて、楽になったか・危うくなったか | |
| レンタルサーバー（`.htaccess`・ファイルを置けば動く）は、なぜ広まり、何を犠牲にしていたか | |
| サーバーの起動時・子プロセスの起動時・リクエストごとに、それぞれ何が作られ、いつ捨てられるか。CGI・Goとどう違うか | |
| インデックスがないと、何件あたりから遅さが分かるか。`OFFSET` の深いページはなぜ遅いか | |
| トランザクションのないMyISAMで、当時の掲示板はどこまで困らずに済んでいたか | |
| アップロードで、サーバーにコードを置かれないためには、どこを何重に守ればよいか | |
