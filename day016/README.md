# day16: LAMP（Linux + Apache + MySQL + PHP）の掲示板

Webスタックの変遷の2つ目（2000年代）。day15のCGIと同じ1ページの掲示板（投稿フォーム・新しい順の一覧・削除キー）を、PHP（`mod_php`）とMySQLで作り直す。day15で「道具がなくて自分で書いたもの」（プロセスの起動・リクエストの読み方・ファイルのロックとID・CSRF対策の置き場所・削除キーのハッシュ）が、LAMPでは何に置き換わり、代わりに何が新しく難しくなったか（SQLインジェクション・セッション・DBの文字コードと権限）を見る。

## ステータス

進行中（2026-10-14〜）。じっくり進めるので、2日以上に分けてもよい

## 位置づけ

- **PHPはApacheのプロセスの中で動かす**（`mod_php`）。day15では、Apacheがリクエストのたびに別のプログラム（Perl）を起動していた。今回は、PHPを実行する部品をApacheの中に組み込み、Apacheのプロセスがそのまま実行する。そのため、Apacheが同時に来たリクエストをさばく方式（MPM）は prefork（1つのプロセスが1度に1つのリクエストだけを受け持つ）にする。用語と仕組みはステップ1に書いた。PHPをApacheから切り離して別のプロセスで動かす形（nginx + PHP-FPM）は、次のLEMPに回す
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

`php/Dockerfile`: 公式の `php:8.5-apache` イメージ（PHP 8.5.11・Apache 2.4.68。OSはDebian 13 trixie）。`compose.yaml` で手元の `public/` を、Apacheがファイルを配るフォルダー（ドキュメントルート `/var/www/html`）にマウントし、`http://localhost:8081/` で開く。day15のCGIは8080のまま残し、ステップ10で並べて比べる。

### 用語

ステップ1から出てくる言葉を、先にまとめておく。

| 用語 | 意味 |
|---|---|
| プロセス | 動いているプログラム1つ分。それぞれに番号（PID）と、自分専用のメモリがある。別のプロセスのメモリは見えない |
| スレッド | 1つのプロセスの中で、同時に進む処理の流れ。同じプロセスのスレッド同士は、メモリを共有する |
| fork | 動いているプロセスが、自分のコピーを作ってプロセスを増やすこと。元を「親」、コピーを「子」と呼ぶ |
| MPM（Multi-Processing Module） | Apacheが、同時に来た複数のリクエストを、プロセスとスレッドでどう手分けするかを決める部品。どれか1つを選んで使う。主なものは下の3つ |
| prefork | MPMの1つ。子プロセスを前もって（pre）forkしておき、1つの子が1度に1つのリクエストだけを受け持つ。スレッドを使わない。一番古い方式 |
| worker / event | MPMの残りの2つ。1つの子プロセスの中に、スレッドをたくさん（既定で25）立て、スレッド1つが1つのリクエストを受け持つ。eventはworkerの改良版で、今のApacheの標準 |
| mod_php | PHPを実行する部品（`libphp.so`）を、Apacheに組み込む形。Apacheのプロセスが、自分の中でPHPを実行する |
| SAPI（Server API） | PHPと、PHPを呼び出す側（Apache・コマンドライン・PHP-FPM など）をつなぐ部分。どこから呼ばれたかで、PHPの動きや効く設定が少し変わる |
| php.ini | PHPの設定ファイル。エラーの出し方・メモリの上限・受け取れる本文の大きさなどを決める |

**なぜpreforkなのか**: 今回のPHPは、スレッドで同時に動かすことを考えていない作り（NTS = Non Thread Safe。`php -v` の最後に出る）。1つのプロセスの中で複数のスレッドが同時にPHPを動かすと、メモリを取り合って壊れる恐れがある。そのため、mod_phpで動かす時は、スレッドを使わないpreforkを選ぶ。

**day15との違い**: day15のApache（`httpd:2.4-alpine`）は、標準のeventで動いていた。スレッドからPerlを直接動かすのではなく、CGIを起動するための専用のプロセス（mod_cgidのデーモン）に頼んで、リクエストごとにPerlのプロセスをforkしていた。

```
day15（CGI）                             day16（mod_php）
Apacheの親 ─ 子（スレッド25本） …        Apacheの親（root）
          └ CGI用のデーモン                ├ 子1（www-data）← PHPが中にいる。1度に1リクエスト
               ├ perl bbs.cgi（1回で終了）  ├ 子2
               ├ perl bbs.cgi（1回で終了）  ├ …
               └ …リクエストのたびに増える  └ 子5   ← 終わらずに次のリクエストを待つ
```

### PHPはApacheのプロセスの中にいる

- `info.php`（`phpinfo()`。PHPの設定を全部表示する関数。公開するサーバーには置かない）の **Server API は `Apache 2.0 Handler`**。PHPがApacheの中から呼ばれている、という意味（コマンドラインから動かすと `cli` になる）
- `apache2ctl -V`（Apacheの作られ方を表示する）の **Server MPM は `prefork`**
- Apacheの設定で、`.php` をPHPに渡しているのは次の2か所:
  - `mods-enabled/php.load` の `LoadModule php_module /usr/lib/apache2/modules/libphp.so`: PHPを実行する部品（共有ライブラリ）を、Apacheの中に読み込む
  - `conf-enabled/docker-php.conf` の `<FilesMatch \.php$> SetHandler application/x-httpd-php </FilesMatch>`: 名前が `.php` で終わるファイルは、中身をそのまま送り返さず、PHPに実行させる。それ以外のファイル（`.html`・画像）は、そのまま送る
- day15では `ScriptAlias /cgi-bin/` で「このフォルダーのファイルは、別のプログラムとして起動する」と設定していた。今回は「起動する」のではなく「Apacheが自分の中で実行する」
- 同じ `docker-php.conf` に `AllowOverride All` があり、各フォルダーに置いた `.htaccess` で、設定を何でも上書きできる状態になっている（下の `header()` の実験で使った。詳しくはステップ11）

### リクエストは、あらかじめ分けて渡される

`env.php`（day15の `env.cgi` と同じことをPHPでやる）に、URLの後ろに `?q=%E3%81%93%E3%82%93&a[]=1&a[]=2`、本文に `name=太郎&body=hello+world&x=%26` を付けてPOSTした。

| 受け取った場所 | 中身 | 意味 |
|---|---|---|
| `$_GET['q']` | `こん` | `%E3%81%93…`（パーセントエンコーディング）が、元の文字に戻っている |
| `$_GET['a']` | `[1, 2]`（配列） | 名前に `[]` を付けると配列になる。PHP独自の決まり |
| `$_POST['body']` | `hello world` | `+` が空白に戻っている |
| `$_POST['x']` | `&` | `%26` が `&` に戻っている（区切りの `&` とは区別されている） |
| `php://input` | `name=太郎&body=hello+world&x=%26` | 本文の元の形。必要なら自分で読める |
| `$_SERVER` | `CONTENT_LENGTH=34`・`GATEWAY_INTERFACE=CGI/1.1`・`HTTP_USER_AGENT=…` など | day15で環境変数として受け取っていたものと同じ名前 |

- day15では、自分で書いた `parse_form` が「`&` と `=` で分ける・`+` を空白に戻す・`%XX` を元のバイトに戻す・UTF-8の文字にする」をやっていた。PHPでは、**スクリプトの1行目が動く前に、PHPがここまで済ませて `$_GET`・`$_POST` に入れている**
- `$_SERVER` に並ぶ名前（`GATEWAY_INTERFACE=CGI/1.1` など）は、CGIの決まり（RFC 3875）の名前そのまま。PHPはCGIの時代に生まれ、その形を受け継いでいる

### プロセスは使い回される

- `env.php` は最初の行に、リクエストを処理したプロセスの番号（PID）を出す。30回続けて叩くと、**PID 17〜21 の5つが、ちょうど6回ずつ受けた**
- day15では、叩くたびにPIDが 95 → 96 → 97 と増えた。リクエストのたびに新しいプロセスを起動して、終わったら消えていたため。今回は、同じ5つのプロセスが、リクエストが終わっても消えずに次を待つ
- `ps`（動いているプロセスの一覧）で見た親子関係:

| PID | 親のPID | ユーザー | 役目 |
|---|---|---|---|
| 1 | 0 | root | Apacheの親。設定を読み、80番ポートを開き、子を作って見張る。自分ではリクエストを処理しない |
| 17〜21 | 1 | www-data | Apacheの子。リクエストを受けてPHPを実行する。1つあたりのメモリは約17 MB |

  親が `root`（管理者）なのは、80番のような1024番より小さいポートを開くのに管理者の権限が要るため。開いた後で、実際にリクエストを処理する子は、権限の小さい `www-data` に切り替えて動く（PHPのコードに穴があっても、管理者の権限は取られないように）

- 子の数は、preforkの設定（`mods-enabled/mpm_prefork.conf`）で決まる:

| 設定 | 値 | 意味 |
|---|---|---|
| `StartServers` | 5 | Apacheが起動した時に作る子の数。30回が5つに分かれたのはこのため |
| `MinSpareServers` | 5 | 手が空いている子が、これより少なくなったら増やす |
| `MaxSpareServers` | 10 | 手が空いている子が、これより多くなったら減らす |
| `MaxRequestWorkers` | 150 | 子の数の上限。1つの子は1度に1つのリクエストしか受け持たないので、同時に処理できるリクエストの上限でもある |
| `MaxConnectionsPerChild` | 0 | 1つの子が、何回の接続を受け持ったら作り直すか。0は「作り直さない」（ステップ5で小さくして試す） |

### php.ini が置かれていない

- `php --ini`（どの設定ファイルを読んだかを表示する）の結果が `Loaded Configuration File: (none)` だった。公式イメージは、設定ファイルのひな形として `php.ini-development`（開発用）と `php.ini-production`（本番用）を置いているだけで、どちらも使っていない
- **設定ファイルがないと、PHPは、PHP自身に組み込まれた既定値で動く**。たとえば、エラーを画面に出す（`display_errors` がオン）、エラーをログに残さない（`log_errors` がオフ）、出力を溜めない（`output_buffering` が0。下の `header()` の実験）
- 開発用と本番用のひな形の違いは、ほぼ**エラーの見せ方だけ**だった:

| 設定 | 開発用 | 本番用 | 意味 |
|---|---|---|---|
| `display_errors` | On | Off | エラーの内容を、ブラウザに返す画面に出すか |
| `display_startup_errors` | On | Off | PHPが起動する時のエラーを画面に出すか |
| `error_reporting` | `E_ALL` | `E_ALL & ~E_DEPRECATED` | どの種類のエラーを報告するか。本番では「将来なくなる書き方」の警告を出さない |
| `zend.exception_ignore_args` | Off | On | エラーの時の呼び出し履歴に、関数に渡した値（パスワードなどが混ざりうる）を含めるか |
| `zend.assertions` | 1 | -1 | `assert()`（開発中だけの確認）を実行するか |

- 次の値は、開発用と本番用で同じ: `output_buffering = 4096`（出力を4096バイトまで溜める）、`max_execution_time = 30`（1つのリクエストを30秒で打ち切る）、`memory_limit = 128M`（1つのリクエストが使えるメモリの上限）、`post_max_size = 8M`（受け取る本文の上限）、`upload_max_filesize = 2M`（アップロードできるファイル1つの上限）
- `expose_php = On`（両方とも）なので、レスポンスのヘッダーに `X-Powered-By: PHP/8.5.11` が付く。Apacheの `Server: Apache/2.4.68 (Debian)` と合わせて、使っているソフトとその版が外から分かる。古い版の弱点を狙う攻撃の手がかりになる（ステップ8で消す）
- `max_execution_time` は、コマンドラインの `php -r` で見ると0（制限なし）、Apacheの中から見ると30だった。PHPは、コマンドラインで動かす時は時間の制限をかけない決まりになっている。**同じPHPでも、どこから呼ばれたか（SAPI）で効く値が変わる**
- OPcache（PHPのファイルを実行できる形に変換した結果を、メモリに取っておいて使い回す仕組み）は、PHP 8.5 から常に組み込みになり、何もしなくても有効だった。違うPIDの子から見ても、取っておいたファイルの数（`cached scripts`）は同じで、変換した結果を子の間で共有している（ステップ5・10）
- 何が効いているか分かるように、Dockerfileで `php.ini-development` を `php.ini` にコピーし、開発中はこれを使うことにした（ステップ8で本番用にする）

### 出力の後の `header()`

`headers.php`: 本文を1行 `echo`（出力）した後に、`header('X-Day16: late')` でヘッダーを足そうとする。

- **HTTPのレスポンスは「ヘッダー → 空行 → 本文」の順に送る**。本文を送り始めたら、もうヘッダーは足せない（day15では `print` の順番を自分で守っていた）
- **出力を溜めない時**（`php.ini` なし、`output_buffering = 0`）: `echo` した瞬間に、PHPはヘッダーと本文をApacheに渡してしまう。そのため `X-Day16` は付かず、本文の中に `Warning: Cannot modify header information - headers already sent by (output started at /var/www/html/headers.php:3)`（ヘッダーはもう送った。出力は3行目で始まった）が出た。**この警告に、サーバーの中のファイルの場所（`/var/www/html/headers.php`）が出ている**。`display_errors` がオンだと、こうした内部の情報が、見に来た人にそのまま見える
- **出力を溜める時**（`output_buffering = 4096`。`public/buffered/.htaccess` に `php_value output_buffering 4096` と書き、そのフォルダーだけ変えた）: 同じコードで `X-Day16: late` が付いた。PHPは、本文を4096バイトになるまで自分の中に溜めておき、まだApacheに渡していないので、その間はヘッダーを足せる
- つまり、**書いたコードが同じでも、設定によって動いたり動かなかったりする**。溜める量（4096バイト）を超える大きなページでは、同じコードがまた失敗する。開発中に動いたのに本番で動かない、という事故のもとになる

### 問いと答え合わせ

ステップ1の後に4つの問いを考え、実験で確かめた（`public/slow.php`・`post_size.php`・`counter.php`・`tenant/`）。

**問1. 同時に20件・200件のリクエストが来たら、子プロセスはどうなるか**

- 考えた答え: 20件なら子を増やして対応する。200件なら150まで増やし、残りは待たされる
- 確かめたこと: 方向は合っていたが、**子はすぐには増えない**。1秒かけて返すページ（`slow.php`）に、Apacheを再起動した直後（子が5つ）から同時に送った
  - 20件: 1秒ごとに数えると、子は 6 → 6 → 7 → 9 と少しずつ増え、全部が終わるまで**1秒ではなく4秒**かかった。終わった直後は13で、15秒後には10（`MaxSpareServers`）まで減った
  - 200件: 子は 6 → 6 → 7 → 9 → 13 → 21 → 69 と増え、上限の150に届く前に、待っていたリクエストが片付いた。全部が終わるまで9秒。半分のリクエストは、返事まで7秒以上待った。断られたものはなく、200件とも200が返った（`ab` の `Failed requests: 39` は、本文のPIDが2桁から3桁になって長さが変わったのを数えただけ）
- preforkは、子が足りない時、1秒待って1つ、また1秒待って2つ、次は4つ…と、1秒に32まで倍々で増やす（Apacheの説明書の決まり）。一度に大量に作ると、サーバーがforkだけで手いっぱいになるのを避けるため。その間、子が受け取れないリクエストは、OSが接続の待ち行列（`ListenBacklog`。既定で511）に並べておく
- つまり、**急にアクセスが増えると、子が増えるまでの数秒、待ちが出る**。アクセスが急に増えるサイトでは、`StartServers` や `MinSpareServers` を大きくして、前もって子を多めに作っておく（その分、メモリを使う。1つあたり約17 MB）

**問2. 大きすぎる本文は、どこで止められているか**

- 考えた答え: 分からない。スクリプトの前の、本文を分ける処理か
- 確かめたこと: 半分正解。9 MB の本文を送った（`post_max_size` は8 MB）
  - **PHPは断らない**。状態コードは200のままで、スクリプトも普通に動いた。ただし、`$_POST` は**空**になり、本文の中に `Warning: PHP Request Startup: POST Content-Length of 9000005 bytes exceeds the limit of 8388608 bytes` が出た。スクリプトから見ると「何も送られてこなかった」のと区別がつかない
  - `php://input` からは、9 MB の本文をそのまま読めた。本文の受け取り自体は止まっておらず、`$_POST` に分けるのをやめただけ
  - この警告は、スクリプトが動く前（`output_buffering` が効き始める前）に出るので、その後の `header()` も失敗した（`Content-Type` が `text/plain` にならず `text/html` のまま）
- day15では、大きさを確かめて413で断るのを自分で書いた。PHPでは `post_max_size` が `$_POST` を作るのを止めるだけなので、**断る（413を返す）のは、アプリかApacheの仕事**になる。Apacheの `LimitRequestBody`（Apache 2.4.54 からの既定は1 GB）を小さくすると、PHPに渡る前に413で断れる。アプリで気づくなら「POSTで、`CONTENT_LENGTH` が0より大きいのに、`$_POST` が空」を確かめる

**問3. 前のリクエストの変数が、次の人のリクエストに残る危険はあるか**

- 考えた答え: ない。リクエストが終わるとメモリの中身は捨てられるはず。プロセスで共有される変数に入れたら、残るかもしれない
- 確かめたこと: 正解。グローバル変数と `static` 変数（関数の中で、呼ばれるたびに値を持ち越す変数）に1を足していく `counter.php` を40回叩くと、**同じPID（17・21）が2回目を受けた時も、どちらも1**だった。PHPは、リクエストが終わるたびに、スクリプトが作った変数を全部捨てる（share-nothing。何も共有しない）。プロセスは使い回しても、PHPの変数は使い回さない
- 「残るかもしれない」の方も正しい。リクエストをまたいで残るものは、ある: OPcache（変換したコード）・持続的なDBの接続・APCu（プロセスの間で共有するメモリ）・セッションのファイル。詳しくはステップ5で確かめる
- day14のGoは逆で、プログラムは起動したまま、グローバル変数をすべてのリクエストで共有する。そのため、同時に書き換えると壊れる（データ競合）ことに気をつける必要がある。PHPでは、この心配がない代わりに、毎回作り直す手間がかかる

**問4. レンタルサーバーで、誰でも `.htaccess` を書けると何が困るか**

- 考えた答え: よく分からない
- 確かめたこと: `public/tenant/.htaccess` に、借りている1人のつもりで `php_value memory_limit -1`（メモリの上限なし）・`max_execution_time 0`（時間の上限なし）・`post_max_size 1G` と書くと、**そのフォルダーのPHPだけ、サーバー全体の制限が外れた**（ほかの場所は128M・30秒・8Mのまま）
- 1台のサーバーを大勢で使うと、子プロセスもメモリもCPUも、全員で分け合っている。1人が制限を外して、重い処理や終わらない処理を動かすと、子とメモリを使い切り、**同じサーバーのほかの人のサイトまで遅くなったり落ちたりする**
- 管理者は、Apacheの設定（`.htaccess` ではない場所）に `php_admin_value` で書くと、その値を `.htaccess` から変えられないように固定できる。`php_admin_value memory_limit 128M` を足すと、`tenant/` の `memory_limit` は128Mに戻った（固定しなかった `max_execution_time` は0のまま）。レンタルサーバーの会社は、こうして「借りた人が変えてよい設定」と「変えてはいけない設定」を分けている（ステップ11）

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
