# day16: LAMP（Linux + Apache + MySQL + PHP）の掲示板

Webスタックの変遷の2つ目（2000年代）。day15のCGIと同じ1ページの掲示板（投稿フォーム・新しい順の一覧・削除キー）を、PHP（`mod_php`）とMySQLで作り直す。day15で「道具がなくて自分で書いたもの」（プロセスの起動・リクエストの読み方・ファイルのロックとID・CSRF対策の置き場所・削除キーのハッシュ）が、LAMPでは何に置き換わり、代わりに何が新しく難しくなったか（SQLインジェクション・セッション・DBの文字コードと権限）を見る。

## ステータス

完了（2026-10-14〜2026-10-15）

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
   - **統計情報とオプティマイザ**（ステップ6の途中で足した）: MySQLは、表の行の数や値の種類の数を、見本を取って見積もり（統計情報）、それを元に読み方を選ぶ。統計が古い・値が偏っている時に、見積もりがどれだけずれ、読み方がどう変わるかを確かめる。ヒストグラム（値の分布の統計）を作ると変わるか、`optimizer_trace` でMySQLが読み方を選んだ理由を読む
   - 読むもの: `EXPLAIN` の各列（`type`・`key`・`rows`・`Extra` の `Using filesort`）、インデックスの作り方と、InnoDBが主キーの順にデータを並べていること（クラスタインデックス）、スロークエリのログの設定（`slow_query_log`・`long_query_time`・`log_queries_not_using_indexes`）
7. **ストレージエンジンとトランザクション**: MySQL 5.5（2010年）より前の既定のエンジンはMyISAMで、トランザクションも行のロックもなかった。削除を「削除の記録のテーブルに書く → 投稿を消す」の2つの操作にし、間で失敗させる。InnoDBでは `ROLLBACK` で両方なかったことになるが、MyISAMでは片方だけ残ることを確かめる。長い読み取りの間に投稿すると、MyISAMはテーブル全体のロックで待たされることも見る。当時のLAMPのDBが、day14のPostgreSQLと比べてどこまでDBの役目を果たしていたかを考える
   - **ロック**（足した）: 2つの接続で、`SELECT … FOR UPDATE`（読んだ行を、終わるまで書き換えさせない）、MySQL特有のすき間のロック（REPEATABLE READで範囲を読むと、その範囲への `INSERT` まで待たされる）、デッドロック（2人が互いを待ち、MySQLが片方を取り消す）を再現する
   - **テーブルの変更中に全部が止まる**（足した）: 長いトランザクションが残っている時に `ALTER TABLE` をすると、メタデータのロックを待ち、その後に来た**すべての `SELECT` まで**待たされる。`ALGORITHM=INSTANT`（一瞬で終わる変更）・`INPLACE`・`COPY` の違いと、`lock_wait_timeout` を見る
   - 読むもの: `SHOW ENGINES`、`SHOW TABLE STATUS`、`autocommit` の既定値と、PDOの `beginTransaction`・`commit`・`rollBack`、分離レベル（`transaction_isolation`。MySQLの既定はREPEATABLE READ、PostgreSQLはREAD COMMITTED）
8. **壊す・守る**:
   - **SQLインジェクション**: SQLを文字列のつなぎ合わせで作った版を用意し、削除キーの確認をすり抜ける・ほかの投稿を全部消す・`UNION` でほかのテーブルを読む、を試す。`mysqli_real_escape_string`（エスケープ）と、プリペアドステートメント（値をSQLと別に送る）で直す。当時のPHPで多かった理由（`mysql_query` と `magic_quotes` の歴史）を調べる
   - **XSS**: `htmlspecialchars` を1か所忘れるとどうなるか（day15と同じ）。テンプレートの中に直接書く形で、忘れやすさは変わったか
     - **`h()` を付けていても防げないXSS**: 投稿に「ホームページのURL」を足し、`javascript:alert(1)` を入れる。HTMLエスケープでは形が変わらないので、`<a href>` に入れるとクリックで動くことを確かめ、`http:`・`https:` だけを許す確認で直す。エスケープは場所（HTMLの本文・属性・URL・JavaScript・CSS）ごとに違う
     - **CSP（最後の守り）**: エスケープを1か所わざと外したまま、`Content-Security-Policy` のヘッダーを付けて、スクリプトが動かなくなるかを確かめる
     - 安全な既定（Blade・Twig・ReactのJSXは、何もしなければエスケープする）に慣れると、抜け道（`dangerouslySetInnerHTML`・`{!! !!}`）やURLの属性で気づけなくなる。後のMVCフレームワーク・Reactの日に、同じ攻撃を試して比べる
   - **CSRF**: day15では状態を持てず、Originヘッダーで断った。今回は `$_SESSION` にCSRFトークンを入れ、フォームに埋めて確かめる。セッションIDのCookie（`PHPSESSID`）と、サーバー側のセッションファイルの中身を見る。Cookieの属性（`HttpOnly`・`SameSite`）とセッション固定化（`session_regenerate_id`）
   - **削除キー**: `password_hash` / `password_verify`。day15では、DESの `crypt` を避けてSHA-512の `crypt` を自分で選んだ。言語の標準に正しいやり方が入っていると何が変わるか
   - **同時に投稿する**: day15と同じ100件の同時投稿で、ロックを書かなくてもIDが重ならないことを確かめる
   - **エラーの見せ方**: `display_errors` がオンのまま公開すると、DBのエラーでパスやSQLが画面に出る。本番の設定（ログにだけ書く）にする
   - 読むもの: 攻撃が通ったSQLを、MySQLの一般ログ（`general_log`）で実際に送られた形のまま見る。プリペアドステートメントで、SQLと値が別々に送られていることもログで確かめる。セッションの設定（`session.cookie_httponly`・`session.cookie_samesite`・`session.use_strict_mode`・`session.save_path`）、`password_hash` の出力の形（`$2y$10$...` の各部分）
9. **ファイルのアップロード**: 投稿に画像を1枚付けられるようにする。拡張子だけで判定すると、画像のふりをした `.php` を上げられ、そのURLを開くとサーバーでコードが動く（Webシェル。LAMPの代表的な事故のもう1つ）ことを確かめる。中身で判定する（`finfo`）・ファイル名をサーバーで付け直す・置き場所をドキュメントルートの外にするか、置き場所ではPHPを動かさない設定にする、で直す。大きなファイル・多くのファイルを送った時に、どの設定で止まるかも見る
   - 読むもの: `$_FILES` の中身と、一時ファイルがいつ消えるか（リクエストの終わり。ステップ5）、`move_uploaded_file` が普通の `rename` と違う点、`upload_max_filesize`・`post_max_size`・`max_file_uploads`・`LimitRequestBody` の関係、マルチパート（`multipart/form-data`）の本文の形（day15のフォームの本文と比べる）
10. **速さ**: day15と同じ `ab` で、静的ファイル・`mod_php` の最小のページ・掲示板・day15のCGI・day14のGoを比べる。OPcache（コンパイル済みのコードの使い回し）のオン・オフ、DBに毎回つなぎ直す時と持続的な接続（ステップ5）の時で、どれだけ変わるか。preforkのプロセス数（`MaxRequestWorkers`）とメモリを見て、同時接続が増えると何が足りなくなるか（次のLEMPにつながる）
    - **バッファプール**（足した）: InnoDBが、データとインデックスをメモリに置いておく場所（`innodb_buffer_pool_size`）。MySQLを再起動した直後（メモリに何もない）と2回目で、同じSQLの速さがどれだけ違うか、メモリから読めた割合を見る
    - 読むもの: OPcacheの設定（`opcache.enable`・`opcache.memory_consumption`・`opcache.validate_timestamps`・`opcache.revalidate_freq`。ファイルを書き換えても反映されない時がある理由）、MySQLの `max_connections` と、持続的な接続でプロセスの数だけ接続が残ること、`ab` の出力の読み方（day15の復習）
11. **レンタルサーバーの世界**: 当時のLAMPが広まった理由を、仕組みとして確かめる
    - `.htaccess`（ディレクトリごとに置ける設定。管理者でなくても書ける）と `mod_rewrite`（`bbs.php?id=3` を `/posts/3` にする）
    - ファイルを置けばすぐ動く（ビルドもデプロイもない。FTPでアップロードしていた時代）
    - 1台のApacheに大勢が同居する時の分け方（`open_basedir`・suEXEC）と、その危うさ
    - DBの管理（phpMyAdmin）とバックアップ（`mysqldump`）
    - **時点を指定した復旧（PITR）**（足した）: `mysqldump` のバックアップの後に、誤って投稿を全部消す。バックアップと、変更の記録（バイナリログ）を使って、「消す直前」まで戻す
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

### 問い

ステップ1の後に4つの問いを考え、実験で確かめた（`public/slow.php`・`post_size.php`・`counter.php`・`tenant/`）。

**問1. 同時に20件・200件のリクエストが来たら、子プロセスはどうなるか**

- 確かめたこと: 子は増えるが、**すぐには増えない**。1秒かけて返すページ（`slow.php`）に、Apacheを再起動した直後（子が5つ）から同時に送った
  - 20件: 1秒ごとに数えると、子は 6 → 6 → 7 → 9 と少しずつ増え、全部が終わるまで**1秒ではなく4秒**かかった。終わった直後は13で、15秒後には10（`MaxSpareServers`）まで減った
  - 200件: 子は 6 → 6 → 7 → 9 → 13 → 21 → 69 と増え、上限の150に届く前に、待っていたリクエストが片付いた。全部が終わるまで9秒。半分のリクエストは、返事まで7秒以上待った。断られたものはなく、200件とも200が返った（`ab` の `Failed requests: 39` は、本文のPIDが2桁から3桁になって長さが変わったのを数えただけ）
- preforkは、子が足りない時、1秒待って1つ、また1秒待って2つ、次は4つ…と、1秒に32まで倍々で増やす（Apacheの説明書の決まり）。一度に大量に作ると、サーバーがforkだけで手いっぱいになるのを避けるため。その間、子が受け取れないリクエストは、OSが接続の待ち行列（`ListenBacklog`。既定で511）に並べておく
- つまり、**急にアクセスが増えると、子が増えるまでの数秒、待ちが出る**。アクセスが急に増えるサイトでは、`StartServers` や `MinSpareServers` を大きくして、前もって子を多めに作っておく（その分、メモリを使う。1つあたり約17 MB）

**問2. 大きすぎる本文は、どこで止められているか**

- 確かめたこと: 9 MB の本文を送った（`post_max_size` は8 MB）
  - **PHPは断らない**。状態コードは200のままで、スクリプトも普通に動いた。ただし、`$_POST` は**空**になり、本文の中に `Warning: PHP Request Startup: POST Content-Length of 9000005 bytes exceeds the limit of 8388608 bytes` が出た。スクリプトから見ると「何も送られてこなかった」のと区別がつかない
  - `php://input` からは、9 MB の本文をそのまま読めた。本文の受け取り自体は止まっておらず、`$_POST` に分けるのをやめただけ
  - この警告は、スクリプトが動く前（`output_buffering` が効き始める前）に出るので、その後の `header()` も失敗した（`Content-Type` が `text/plain` にならず `text/html` のまま）
- day15では、大きさを確かめて413で断るのを自分で書いた。PHPでは `post_max_size` が `$_POST` を作るのを止めるだけなので、**断る（413を返す）のは、アプリかApacheの仕事**になる。Apacheの `LimitRequestBody`（Apache 2.4.54 からの既定は1 GB）を小さくすると、PHPに渡る前に413で断れる。アプリで気づくなら「POSTで、`CONTENT_LENGTH` が0より大きいのに、`$_POST` が空」を確かめる

**問3. 前のリクエストの変数が、次の人のリクエストに残る危険はあるか**

- 確かめたこと: グローバル変数と `static` 変数（関数の中で、呼ばれるたびに値を持ち越す変数）に1を足していく `counter.php` を40回叩くと、**同じPID（17・21）が2回目を受けた時も、どちらも1**だった。PHPは、リクエストが終わるたびに、スクリプトが作った変数を全部捨てる（share-nothing。何も共有しない）。プロセスは使い回しても、PHPの変数は使い回さない
- ただし、リクエストをまたいで残るものもある: OPcache（変換したコード）・持続的なDBの接続・APCu（プロセスの間で共有するメモリ）・セッションのファイル。詳しくはステップ5で確かめる
- day14のGoは逆で、プログラムは起動したまま、グローバル変数をすべてのリクエストで共有する。そのため、同時に書き換えると壊れる（データ競合）ことに気をつける必要がある。PHPでは、この心配がない代わりに、毎回作り直す手間がかかる
- Goで確かめた（手元の使い捨てのプログラム）: 1000個のゴルーチンが、共有の変数に1を足すと、**ロックなしでは955・953・959**（毎回違い、1000にならない）、`sync.Mutex` でロックすると1000。`count++` は「読む → 1を足す → 書く」の3つの動きで、2つが同時に読むと1回分が消える（day15で、2つのプロセスが同じ「最後のID」を読んでIDが重なったのと同じ形）。`go run -race` で動かすと、`WARNING: DATA RACE` と、ぶつかった行（読んだ側と書いた側）を教えてくれる
- ポインタやメモリを意識する言語でも、これは防げない。Goは、ガベージコレクションで「消したメモリを使う」ような壊れ方は防ぐが、**同時に書き換えることは防がない**。Goのサーバーでは、(1) リクエストの中だけで使う値は、ハンドラーの中の変数にする（PHPと同じで、リクエストが終われば捨てられる）、(2) 共有するものは、同時に使っても安全に作られたものにする（day14では、DBの接続プール `pgxpool.Pool` と、起動時に1回作って読むだけの正規表現だけを共有していて、リクエストの途中で書き換える共有の値はない）、(3) どうしても書き換えるなら、`sync.Mutex`・`sync/atomic`・チャネルで順番を守る、の3つで使い分ける。テストを `-race` 付きで動かして見張る

**問4. レンタルサーバーで、誰でも `.htaccess` を書けると何が困るか**

- 確かめたこと: `public/tenant/.htaccess` に、借りている1人のつもりで `php_value memory_limit -1`（メモリの上限なし）・`max_execution_time 0`（時間の上限なし）・`post_max_size 1G` と書くと、**そのフォルダーのPHPだけ、サーバー全体の制限が外れた**（ほかの場所は128M・30秒・8Mのまま）
- 1台のサーバーを大勢で使うと、子プロセスもメモリもCPUも、全員で分け合っている。1人が制限を外して、重い処理や終わらない処理を動かすと、子とメモリを使い切り、**同じサーバーのほかの人のサイトまで遅くなったり落ちたりする**
- 管理者は、Apacheの設定（`.htaccess` ではない場所）に `php_admin_value` で書くと、その値を `.htaccess` から変えられないように固定できる。`php_admin_value memory_limit 128M` を足すと、`tenant/` の `memory_limit` は128Mに戻った（固定しなかった `max_execution_time` は0のまま）。レンタルサーバーの会社は、こうして「借りた人が変えてよい設定」と「変えてはいけない設定」を分けている（ステップ11）

## ステップ2: MySQLの準備（2026-10-14）

`compose.yaml` に `db`（公式の `mysql:9.7`。9.7.2、今の長期サポート版）を足した。最初に起動した時（データが空の時）だけ、`db/init/01_schema.sql` を管理者（root）で実行して、データベース・テーブル・アプリ用のユーザーを作る。PHPのイメージには、MySQLにつなぐ拡張（`pdo_mysql`・`mysqli`）を `docker-php-ext-install` で足した。`public/db_check.php` でつながることを確かめた。

### 用語

| 用語 | 意味 |
|---|---|
| 文字コード（character set） | 文字を、どんなバイトの並びで表すかの決まり。`utf8mb4`（UTF-8）では「こ」は `E3 81 93` の3バイト、絵文字の「🍣」は4バイト |
| 照合順序（collation） | 文字どうしを比べる時・並べる時の決まり。「`A` と `a` を同じとみなすか」「`ハ` と `パ` を同じとみなすか」など。1つの文字コードに、照合順序がいくつもある |
| 照合順序の名前の読み方 | `utf8mb4_0900_ai_ci` なら、文字コードが `utf8mb4`、`0900` はUnicodeの比べ方の規格（UCA 9.0.0）、`ai` は accent insensitive（濁点・半濁点やアクセントを区別しない）、`ci` は case insensitive（大文字・小文字を区別しない）。`as`・`cs` は区別する、`ks` はひらがなとカタカナを区別する、`ja` は日本語用、`bin` はバイトのまま比べる |
| `sql_mode` | MySQLが、おかしな値を入れようとした時に、エラーにするか、直して入れて警告だけにするか、などを決める設定 |
| ストレージエンジン | MySQLの中で「データをディスクにどう置くか・どうロックするか・壊れた時にどう戻すか」を受け持つ部品。MySQLは、SQLを読んで実行の手順を決める上の部分と、データを実際に読み書きする下の部分（ストレージエンジン）に分かれていて、下の部分をテーブルごとに選べる。`information_schema.ENGINES` で見ると、InnoDB（既定）のほか、MyISAM・MEMORY（メモリだけ）・CSV（CSVファイル）・BLACKHOLE（書いたものが全部消える）などがあり、トランザクションに対応しているのはInnoDBだけだった。PostgreSQLにはこの仕組みがなく、エンジンは1つ |
| InnoDB | 今のMySQLの既定のストレージエンジン（MySQL 5.5 から）。トランザクション（まとめて成功か、まとめてなかったことにするか）、行ごとのロック、外部キー、落ちた時の復旧がある。テーブル1つが1つのファイル（`/var/lib/mysql/bbs/posts.ibd`）になり、ほかに、変更を先に書いておく記録（redoログ `#innodb_redo/`。落ちた時に、これを見てやり直す）と、変更前の値の記録（undoログ `undo_001`。`ROLLBACK` と、ほかの人が書き換え中でも前の値を読めるようにするのに使う）がある |
| 権限（privilege）・`GRANT` | ユーザーごとに、どのデータベース・テーブルに、どの操作（`SELECT`・`INSERT` など）をしてよいかを決めること。day13のSupabaseでも、`GRANT` でロールに権限を渡した |

### テーブル（`db/init/01_schema.sql`）

| 列 | 型 | 意味 |
|---|---|---|
| `id` | `INT UNSIGNED AUTO_INCREMENT` | 番号はMySQLが1・2・3…と振る。`UNSIGNED`（マイナスなし）で約42億まで。day15では、ファイルの最後のIDに自分で1を足していた |
| `name` | `VARCHAR(30)` | 30**文字**まで（バイトではない）。day15で `use utf8` をして文字で数えたのを、DBが受け持つ |
| `body` | `VARCHAR(500)` | 本文。500文字まで |
| `delete_key_hash` | `VARCHAR(255)` | 削除キーのハッシュ（ステップ8で `password_hash` を入れる） |
| `created_at` | `DATETIME DEFAULT CURRENT_TIMESTAMP` | 入れた時の日時をMySQLが入れる。`TIMESTAMP` 型は2038年1月19日までしか入らない（UNIX時間を32ビットで持つ）ので、`DATETIME` にした |

- `ENGINE = InnoDB`: データを保存する仕組み（ストレージエンジン）。トランザクションと行ごとのロックがある。昔の既定はMyISAMで、どちらもなかった（ステップ7で比べる）
- 文字コードと照合順序は書かず、サーバーの既定（`utf8mb4`・`utf8mb4_0900_ai_ci`）にした。この既定に何が起きるかは、下の照合順序の実験を参照

### サーバーの既定の設定（`SHOW VARIABLES`）

| 設定 | 値 | 意味 |
|---|---|---|
| `character_set_server` / `collation_server` | `utf8mb4` / `utf8mb4_0900_ai_ci` | 新しく作るデータベース・テーブルの既定。MySQL 8.0 から。5.7までは `latin1` / `latin1_swedish_ci` が既定で、これが日本語の文字化けの大きな原因だった |
| `character_set_client` / `connection` / `results` | （接続ごと） | 「つないできた相手が、どの文字コードで送ってくるか・どの文字コードで返すか」。接続ごとに決まる（下の実験） |
| `sql_mode` | `STRICT_TRANS_TABLES` ほか | おかしな値はエラーで止める（下の実験）。MySQL 5.7 から既定 |
| `default_storage_engine` | `InnoDB` | 5.5 から |
| `time_zone` | `SYSTEM`（= UTC） | `CURRENT_TIMESTAMP` はUTCで入る。日本時間で見せるのは表示する時（day15と同じ方針） |
| `transaction_isolation` | `REPEATABLE-READ` | トランザクションの分離レベル。PostgreSQL（day14）の既定は READ COMMITTED（ステップ7） |

### 接続の文字コードが食い違うと、文字化けする

- コンテナの中で `mysql` コマンドを打つと、**`character_set_client` が `latin1`**（西ヨーロッパの文字コード）だった。コンテナに言語の設定（ロケール）がなく、`mysql` コマンドが昔からの既定の latin1 を名乗ったため
- この接続で「こんにちは」を入れると、MySQLは「latin1の文字が15個届いた」と受け取り、1文字ずつ utf8mb4 に変換して保存した。本当は「UTF-8で5文字（15バイト）」だったものが、**15文字（33バイト）の別の文字列**になった（二重エンコード）
  - latin1でつないで読むと、逆の変換がかかって「こんにちは」と**正しく見える**
  - utf8mb4でつなぐPHPから読むと、`ã“ã‚“ã«ã¡ã¯` と化けた
- 入れた本人には正しく見えるので、**別の人（別のプログラム）が読むまで気づけない**。文字コードは、テーブル・サーバーだけでなく、**接続ごと**にも決まっていて、どこか1つ食い違うと壊れる。PHPでは、DSN（つなぎ先の書き方）に `charset=utf8mb4` を書いて、接続の文字コードを決める。`mysql` コマンドでは `--default-character-set=utf8mb4` を付ける

### `utf8` は絵文字が入らない。当時の `sql_mode` は黙って壊す

- `CHARACTER SET utf8` でテーブルを作ると、`'utf8' is currently an alias for the character set UTF8MB3` と警告が出て、実際は **`utf8mb3`（1文字3バイトまで）** になった。MySQLの `utf8` は、UTF-8のうち3バイトまでの文字しか扱えない、MySQLだけの不完全なもの。4バイトの絵文字（🍣）や一部の漢字（𠮷）が入らない。そのために後から作られたのが `utf8mb4`（mb4 = 最大4バイト）
- 今の `sql_mode`（STRICT）で `寿司🍣` を入れると、`ERROR 1366: Incorrect string value: '\xF0\x9F\x8D\xA3'` で止まった
- **当時の `sql_mode`（空。MySQL 5.6 までの既定）にすると、エラーにならなかった**: `寿司🍣` は `寿司?` になり、11文字の文字列は10文字に切り捨てられて入った。どちらも警告が出るだけで、PHPのコードから警告を見なければ、データが黙って壊れる。STRICTでは `ERROR 1406: Data too long` で止まる

### 照合順序で、何が「同じ」になるかが変わる

照合順序ごとに、2つの文字列を `=` で比べた（1 = 同じとみなす、0 = 違う）。

| 照合順序 | ハハ = パパ | ハハ = はは | ハハ = ﾊﾊ（半角） | ツ = ッ | A = a | 🍣 = 🍺 |
|---|---|---|---|---|---|---|
| `utf8mb4_bin` | 0 | 0 | 0 | 0 | 0 | 0 |
| `utf8mb4_general_ci` | 0 | 0 | 0 | 0 | 1 | **1** |
| `utf8mb4_unicode_ci` | **1** | 1 | 1 | 1 | 1 | **1** |
| `utf8mb4_0900_ai_ci`（今の既定） | **1** | 1 | 1 | 1 | 1 | 0 |
| `utf8mb4_0900_as_ci` | 0 | 1 | 1 | 1 | 1 | 0 |
| `utf8mb4_ja_0900_as_cs` | 0 | 1 | 1 | 0 | 0 | 0 |
| `utf8mb4_ja_0900_as_cs_ks` | 0 | 0 | 1 | 0 | 0 | 0 |

- **今の既定（`0900_ai_ci`）では「ハハ」と「パパ」が同じ**になる。`ai`（濁点・半濁点を区別しない）のため。掲示板で「パパ」を検索すると、「ハハ」の投稿も出てくる。名前を一意にしたい（同じ名前は1人だけ）時には、「ハハ」さんがいると「パパ」さんが登録できない
- 古い `general_ci`・`unicode_ci` では、**「🍣」と「🍺」が同じ**（寿司ビール問題）。4バイトの文字を、全部同じ重さとして比べていたため
- `bin` はバイトのまま比べるので、全部違う。ひらがな・カタカナ・半角まで区別したいなら `ja_0900_as_cs_ks`（それでも半角と全角は同じ）
- day15で話した、会社のSQL Serverの `Japanese_CI_AS` も同じ種類の決まり（CI = 大文字・小文字を区別しない、AS = 濁点を区別する）。照合順序を後から変えると、検索の結果や一意の制約の判定が変わるので、簡単には置き換えられない
- 掲示板のテーブルは、今は名前や本文で検索しないので既定のままにした。検索を作る時に見直す

### PHPの接続の照合順序は、サーバーの既定と違う

- `db_check.php` で見ると、PHPの接続は `collation_connection = utf8mb4_general_ci` だった（サーバーの既定は `0900_ai_ci`）。PHPのMySQLドライバー（mysqlnd）は、`charset=utf8mb4` を頼むと、昔からの `utf8mb4_general_ci` で接続する
- `collation.php` で確かめると、**文字列どうし**の `'ハハ' = 'パパ'` は0（接続の `general_ci` で比べる）、**列と比べる** `WHERE name = 'パパ'` は「ハハ」の行が1件見つかった（列の `0900_ai_ci` で比べる）。比べる時は、列の照合順序の方が、接続の照合順序より優先される
- 同じアプリ・同じ文字列なのに、どこで比べるかで結果が変わる。列と比べることがほとんどなので普段は困らないが、テーブルを作る時に照合順序を書いておくと、どこで何が使われるかが分かりやすい

### アプリ用のユーザーと権限

- `bbs_app` には、`GRANT SELECT, INSERT, DELETE ON bbs.*` だけを渡した。`SHOW GRANTS` の `GRANT USAGE ON *.*` は「つなぐことだけはできる（権限なし）」の意味
- `bbs_app` で試すと、`UPDATE`・`DROP TABLE`・`ALTER TABLE`・`CREATE TABLE` は全部 `ERROR 1142 ... command denied` で断られた。`mysql.user`（ユーザーの一覧）や、別のデータベースも読めない
- ステップ8のSQLインジェクションでは、攻撃者は**アプリのユーザーの権限で**SQLを動かす。権限を絞っておくと、テーブルを消す・ほかのデータベースを読む、はできない。ただし `DELETE` はあるので、投稿を全部消されることは防げない（権限で防げるのは「できること」の範囲まで）
- `mysql.user`（root で見た）: パスワードは `caching_sha2_password`（SHA-256を元にした方式。MySQL 8.0 からの既定）のハッシュで保存されている。`Select_priv` などの列はサーバー全体への権限で、`bbs_app` は全部 `N`（データベースごとの権限は `mysql.db` に別にある）
- `root` が `localhost` と `%`（どこからでも）の2つある。公式イメージは、コンテナの外からつなげるように root を `%` で作る。`compose.yaml` でポートを `127.0.0.1:3307` に限っているので手元からしか届かないが、ポートを外に開くと root にどこからでもつなげてしまう

### 寄り道: CSVエンジンで、外部への連携用のCSVを書き出せるか

ストレージエンジンをテーブルごとに選べるなら、CSVエンジンのテーブルに書けば、そのまま連携用のCSVになるのでは、と試した（実験用のデータベース `lab` で。終わったら消した）。

- テーブルのファイル（`/var/lib/mysql/lab/export.CSV`）に、`1,"ハハ","改行\nと\"引用符\"と,カンマ"` と書かれた。ただし、改行と `"` は `\n`・`\"` で書かれる。CSVの一般的な決まり（RFC 4180。`"` は `""` と2つ重ね、改行はそのまま入れる）と違うので、Excelなどでそのまま読むと崩れる
- NULLを許す列は作れない（`doesn't support nullable columns`）。インデックスも作れない（`max 0 keys allowed`）
- 同じトランザクションの中で、InnoDBのテーブルとCSVのテーブルに書こうとすると、MySQLが断った（`Statement violates GTID consistency`）。CSVエンジンはトランザクションがなく、`ROLLBACK` しても取り消せないので、両方をそろえて書くことはできない（今のMySQLは、複製の仕組み（GTID）のために、混ぜること自体を止める）
- ファイルを外から書き足すと、`FLUSH TABLES` するまでMySQLは気づかなかった。書き足しの時のシェルの書き間違いで、MySQLの知らないファイル（`export*.CSV`）がデータのフォルダーに残ると、`DROP DATABASE` してもフォルダーが消えず、同じ名前で作り直せなくなった（手で消して直した）。**DBのファイルを外から触ると、MySQLの管理と食い違って壊れる**
- ファイルはDBのサーバーの中（`/var/lib/mysql`）にできる。AWSのRDSやGoogleのCloud SQLなどのマネージドのDBでは、サーバーのファイルに触れないので、取り出せない
- 結論: 連携用のCSVには向かない。アプリでCSVを作る（PHPの `fputcsv`）、`SELECT ... INTO OUTFILE`（`FILE` の権限が要り、書ける場所は `secure_file_priv`（`/var/lib/mysql-files/`）に限られる）、`mysql --batch`（タブ区切り）を使う。変更を次々に外へ流したいなら、MySQLの変更の記録（バイナリログ）を読む仕組み（CDC。Debeziumなど）を使う
- CSVエンジンが実際に使われている所: MySQL自身の `mysql.general_log`（届いたSQLを全部残すログ）と `mysql.slow_log`（遅いSQLのログ）は、ログをテーブルに出す設定にした時、CSVエンジンのテーブルになる（ステップ6・8で使う）

### 問い

**問1. `01_schema.sql` を書き換えて `docker compose up` し直すと、テーブルは変わるか**

- `/docker-entrypoint-initdb.d` のSQLは、データの置き場所（ボリューム `db-data`）が空の時だけ動く。`docker compose down -v` でボリュームごと消すと、次の起動でもう一度動く。ただし、**データも全部消える**
- 本番のように消せないデータがある時は、変更を `ALTER TABLE` のSQLとして書き、順番に当てていく（マイグレーション）。どこまで当てたかを、DBの中の表に記録して管理する道具（Goなら golang-migrate など）を使う

**問2. day15のテキストファイルでは、文字化けはどこで起きる可能性があったか。MySQLと比べるとどうか**

- day15で文字コードを決めていたのは、**バイトと文字が入れ替わる境目**の全部だった。ブラウザから届いたバイトを文字にする所（`decode('UTF-8', ...)`）、ファイルに書く・読む所（`:encoding(UTF-8)`）、ブラウザに返す所（`binmode STDOUT` と、ヘッダーの `charset=UTF-8`）。どれか1つを忘れると化ける
- MySQLでは、この境目が増え、しかも**MySQLが黙って変換する**。接続（`character_set_client`・`connection`・`results`）、テーブル・列の文字コード、サーバーの既定。day15では、自分のコードの中で境目が見えていたが、MySQLでは設定の値として隠れているので、設定の意味を知らないと気づけない

**問3. 「削除キーを知っている人だけが消せる」は、DBの権限で守れるか**

- **今の作りでは、DBの権限では守れない**。理由は2つ
  - **MySQLにはRLS（行ごとの権限）がない**。RLSはPostgreSQL（day13のSupabase）の機能。MySQLの `GRANT` は、テーブルや列の単位までで、「この行だけ消してよい」は書けない
  - **DBは、つないできた人が誰か分からない**。PHPのアプリは、見に来た人が誰でも、同じ `bbs_app` のユーザーでつなぐ。day13のRLSが働いたのは、Supabaseが、ログインした人のトークン（JWT）をDBに渡し、`auth.uid()` で「誰か」を見分けられたから。今回は、ログインがなく、削除キーを知っていることだけが手がかり
- そのため、今回はPHPのコードで守る: 削除キーのハッシュを読み、`password_verify` で確かめてから `DELETE` する（ステップ8）。PHPのコードに穴があれば、`bbs_app` の `DELETE` の権限で何でも消せる
- DBで守る方法もある。`bbs_app` に `DELETE` を渡さず、「IDと削除キーを受け取り、合っていれば消す」ストアドプロシージャ（DBの中に置く関数）を作って、その実行（`EXECUTE`）だけを許す。こうすると、PHPに穴があっても、削除キーを知らずには消せない。ただし、MySQLには `password_hash` と同じbcryptがないので、ハッシュの方式を合わせる工夫が要る

## ステップ3: 読む（2026-10-14）

`public/bbs.php` で、投稿を新しい順に表示する。画面（投稿フォーム・件数・一覧・削除フォーム）はday15の `bbs.cgi` と同じにした。フォームはまだ動かない（ステップ4）。DBにつなぐ処理とエスケープは、ほかのページでも使うので `public/db.php` に分けた。確かめるために、root で3件入れた（改行あり・`<script>` あり・絵文字と𠮷）。

### ファイルの形: 上でデータを用意し、下のHTMLに埋め込む

```php
<?php
require __DIR__ . '/db.php';
$posts = db()->query('SELECT id, name, body, created_at FROM posts ORDER BY id DESC')->fetchAll();
?>
<!DOCTYPE html>
…
<p><?= count($posts) ?>件</p>
<?php foreach ($posts as $p): ?>
<p><b><?= h($p['name']) ?></b> …</p>
<p><?= nl2br(h($p['body'])) ?></p>
<?php endforeach; ?>
```

- PHPのファイルは、**`<?php` と `?>` の間だけがPHPのコードで、外側はそのまま出力される文字**。ファイル全体が「HTMLの中に、ところどころコードが埋まっている」形になる。day15では、HTMLを全部 `print` の文字列として書いていたのと逆
- `<?= 式 ?>` は `<?php echo 式; ?>` の短い書き方。値を1つ出す時に使う
- `foreach (...):` と `endforeach;` は、`{` `}` の代わりの書き方。HTMLの間に挟んだ時に、どの `}` がどの `{` か分かりにくくなるのを避ける
- `?>` の直後の改行1つは、PHPが食べて出力しない（`?>` で終わる行の後ろに、余計な空行が出ないように）
- `db.php` は、最後の `?>` を書いていない。`?>` の後ろに空白や改行が1つでも残ると、それが出力になり、`require` したページで、その後の `header()` が失敗する（ステップ1の `headers.php` と同じこと）。PHPだけのファイルは `?>` を書かないのが決まりになっている

### day15の `bbs.cgi` と比べて、消えたもの

| day15で自分で書いたもの | day16では |
|---|---|
| ファイルを開いて1行ずつ読み、タブで分ける（`read_posts`） | `SELECT` 1行。行は `['id' => 1, 'name' => …]` の形で返ってくる |
| `\n`・`\t` を元に戻す（`unescape_field`） | 要らない。DBは改行もタブもそのまま持てる |
| 読む間のロック（`flock` の `LOCK_SH`） | 要らない。InnoDBが、書いている途中の行を見せない |
| 古い順に追記したものを逆にする（`reverse`） | `ORDER BY id DESC` |
| `escape_html`（5つの文字を置き換える9行） | `htmlspecialchars`（`db.php` の `h()`） |
| 改行を `<br>` にする（`s/\n/<br>\n/g`） | `nl2br` |
| タイムゾーン（`TZ=JST-9`。Alpineにタイムゾーンのデータがなかった） | `DateTimeZone('Asia/Tokyo')`。PHPは自分の中にタイムゾーンのデータを持っているので、OSに頼らない |
| `Content-Type` と `charset` のヘッダーを書く | 書かなくても、PHPが `Content-Type: text/html; charset=UTF-8` を付ける（`php.ini` の `default_charset` が UTF-8） |

### PDOの設定（`db.php`）

| 設定 | 意味 |
|---|---|
| DSN の `charset=utf8mb4` | 接続の文字コード（ステップ2）。書かないと、接続の既定に任せることになり、文字化けしうる |
| `PDO::ATTR_ERRMODE => ERRMODE_EXCEPTION` | SQLが失敗したら、例外を投げて処理を止める。PHP 8.0 からの既定。それより前は、黙って `false` を返すだけだったので、確かめ忘れると、失敗したまま先へ進んだ |
| `PDO::ATTR_DEFAULT_FETCH_MODE => FETCH_ASSOC` | 行を、列の名前をキーにした配列で受け取る。既定（`FETCH_BOTH`）は、`$p['name']` と `$p[1]` の両方が入った配列になり、2倍の大きさになる |
| `PDO::ATTR_EMULATE_PREPARES => false` | プリペアドステートメント（SQLと値を分けて送る）を、PHPの中でまねず、MySQLに任せる。MySQL用のPDOは、既定ではPHPの中でまねる（ステップ8で、MySQLのログで違いを見る） |

### `htmlspecialchars` の引数

`h()` は `htmlspecialchars($s, ENT_QUOTES | ENT_SUBSTITUTE | ENT_HTML5, 'UTF-8')`。それぞれの意味を、コマンドラインで確かめた。

- **`ENT_QUOTES`（`'` もエスケープする）**: PHP 8.0 までの既定は `ENT_COMPAT` で、`"` だけをエスケープし、`'` はそのままだった。`x' onmouseover='alert(1)` を入れると、`ENT_COMPAT` では `'` が残り、`<input value='…'>` のように `'` で囲んだ属性に入れると、属性を閉じて `onmouseover` を差し込まれる。8.1 からは、引数なしでも `&#039;` にする。**古いPHPのコードや記事をそのまま真似ると、ここが抜ける**
- **`ENT_SUBSTITUTE`（正しくないUTF-8を置き換える）**: UTF-8として正しくないバイト（`abc\xff`）を渡すと、`ENT_QUOTES` だけでは**空の文字列**が返ってきた（投稿が消えたように見える）。`ENT_SUBSTITUTE` を付けると、正しくない所だけ `�` に置き換えて `abc�` になる
- **`ENT_HTML5`**: `'` を `&#039;` ではなく `&apos;` にするなど、HTML5の書き方にする
- **`'UTF-8'`**: 入力の文字コード。PHP 5.4 から既定がUTF-8になった。それより前は ISO-8859-1 で、Shift_JISなどの日本語の一部のバイトを、記号と間違えて壊すことがあった
- **エスケープと `nl2br` の順番**: `nl2br(h($body))` は、エスケープしてから改行を `<br />` にする。逆の `h(nl2br($body))` では、PHPが入れた `<br />` までエスケープされて `&lt;br /&gt;` と表示された。day15で `escape_html` の後に `<br>` にしたのと同じ理由

### DBが止まっていると、何が見えるか

`docker compose stop db` で止めて `bbs.php` を開いた。

- 状態コードは**200**のまま、画面に `Fatal error: Uncaught PDOException: … getaddrinfo for db failed` と、呼び出しの履歴（スタックトレース）が出た
- 履歴には、DBのホスト名（`mysql:host=db;d...`）・ユーザー名（`bbs_app`）・サーバーの中のファイルの場所（`/var/www/html/db.php`）が出ていた。開発用の設定（`display_errors = On`・`zend.exception_ignore_args = Off`）のため
- **パスワードは `Object(SensitiveParameterValue)` と伏せられていた**。PHP 8.2 から、関数の引数に「秘密」の印（`#[\SensitiveParameter]`）を付けられるようになり、PDOのパスワードには最初から付いている。それより前のPHPでは、ここにパスワードがそのまま出ていた
- 本番の設定でどうなるかは、ステップ8で確かめる

### 寄り道: JavaScriptの中に値を入れる時のエスケープ

`public/lab/js_context.php`: 名前 `'); alert(1); //` を、`<button onclick="greet('…')">` の中に入れた。ブラウザは、まず属性をHTMLとして読み（`&apos;` などの文字参照を元の文字に戻し）、その結果をJavaScriptとして動かす。

| 入れ方 | 出力 | ブラウザが動かすJavaScript | 結果 |
|---|---|---|---|
| 1. `h()` だけ | `greet('&apos;); alert(1); //')` | `greet(''); alert(1); //')` | **XSS**。HTMLとして読む時に `&apos;` が `'` に戻り、JavaScriptの文字列を閉じてしまう |
| 2. `json_encode` だけ | `greet("\u0027); …")` | `greet(` | 壊れる。`json_encode` が付ける外側の `"` が、`onclick="…"` の属性を閉じる |
| 3. `json_encode` してから `h()` | `greet(&quot;\u0027); …&quot;)` | `greet("\u0027); alert(1); \/\/")` | 安全。名前は、ただの文字列として `greet` に渡る |
| 4. `<script>` の中に `json_encode` | `const name = "\u0027); alert(1); \/\/";` | 同じ | 安全。`<script>` の中では文字参照は戻らないので、`h()` は重ねない |

- **HTMLとJavaScriptを1回でまとめてエスケープする方法はない**。値が入る場所が「HTMLの属性の中の、JavaScriptの文字列の中」なら、内側（JavaScript）のエスケープをしてから、外側（HTML）のエスケープを重ねる。場所が変われば、重ね方も変わる
- `json_encode` に `JSON_HEX_TAG | JSON_HEX_AMP | JSON_HEX_APOS | JSON_HEX_QUOT` を付けると、`<`・`>`・`&`・`'`・`"` を `\u003C` のような形にする。`<script>` の中に `</script>` を入れられて、スクリプトの終わりにされるのを防ぐ
- 実際の開発では、**JavaScriptのコードの中に値を埋め込まない**ようにする。値は `data-name="<?= h($name) ?>"`（HTMLの属性。`h()` だけで済む）や、`<script type="application/json">`（JSONとして置いておく）に入れ、JavaScriptからは `element.dataset.name`・`JSON.parse(element.textContent)` で読む。表示は `textContent`（文字として入れる）を使い、`innerHTML`（HTMLとして入れる）は使わない。ReactやGoの `html/template` は、値が入る場所を見て、エスケープの仕方を自動で選ぶ

### 問い

`public/step3/` に実験用のページを置いた。

**問1. `h()` を1か所消したらどうなるか。埋め込む書き方で、エスケープは忘れにくくなったか**

- `h()` がしていること: **HTMLにとって特別な意味を持つ5つの文字を、「その文字を表示して」という書き方（文字参照）に置き換える**。`<` → `&lt;`、`>` → `&gt;`、`&` → `&amp;`、`"` → `&quot;`、`'` → `&#039;`。ブラウザは `&lt;` を「タグの始まり」ではなく「`<` という文字」として表示する。一般に「HTMLエスケープ」と呼ぶ（day15の `escape_html` と同じ）
- 確かめたこと: 名前に `<img src=x onerror=alert(1)>` を入れた（28文字。名前の上限の30文字に収まるので、文字数の制限では防げない）
  - `bbs.php`（`h()` あり）: `&lt;img src=x onerror=alert(1)&gt;` と出て、文字のまま表示される
  - `step3/noescape.php`（名前の `h()` だけ消した）: `<img src=x onerror=alert(1)>` がタグのまま出る。ブラウザは画像を読もうとして失敗し、`onerror` に書かれたスクリプトを動かす。`alert(1)` の代わりに、Cookieを外に送るスクリプトも書ける
- 忘れにくくなったか: **変わらない、むしろ忘れやすい**。PHPでは、何もしない `<?= $p['name'] ?>` が一番短い書き方で、そのまま出す（エスケープしない）のが既定。エスケープは、毎回 `h()` を付けることを人が覚えておく「お作法」で、day15の `print` と同じく、1か所忘れたらXSSになる。当時のPHPの掲示板でXSSが多かったのは、このため
- 後の時代のテンプレート（Laravelの Blade の `{{ $name }}`、Twig、ReactのJSX）は逆で、**何もしなければエスケープし、エスケープしたくない時だけ、わざと別の書き方（Bladeの `{!! !!}`、Reactの `dangerouslySetInnerHTML`）をする**。「忘れると危ない」から「わざとやらないと危なくならない」に変えた。MVCフレームワークの日（Webスタックの変遷の4つ目）で比べる

**問2. `db.php` の最後に `?>` を書き、その後ろに改行が2つ残っていたら、何が起きるか**

- 仕組み: PHPのファイルは、`<?php` 〜 `?>` の外側を、そのまま出力する（このステップの最初に書いた決まり）。`?>` の直後の改行1つだけはPHPが食べるが、**2つ目からは「HTMLの文字」として出力される**。`require` で読み込んだファイルでも同じで、読み込んだ瞬間に出力される
- 確かめたこと: `step3/lib_trailing.php`（関数を1つ定義して、`?>` の後ろに改行を3つ）を `require` してから、`header('Location: /bbs.php', true, 303)` でリダイレクトする `redirect.php` を作った
  - **出力を溜めない時**（`output_buffering = 0`。`step3/nobuffer/`）: 本文の先頭に改行が2つ出て、その時点でヘッダーが送られてしまい、`Warning: Cannot modify header information - headers already sent by (output started at /var/www/html/step3/lib_trailing.php:5)` が出た。リダイレクトはされず、**200で、警告だけの白い画面**になった。投稿の後のリダイレクト（ステップ4）がこうなると、投稿したのに画面が進まない
  - **出力を溜める時**（`output_buffering = 4096`）: 303でリダイレクトされた。ただし本文に改行が2つ入っている。HTMLでは気づかないが、画像やCSVやJSONを返すページでは、先頭に余計なバイトが付いて壊れる
- 警告の `output started at …lib_trailing.php:5` が手がかりになる。「どのファイルの何行目から出力が始まったか」なので、ここを見れば、余計な出力の場所が分かる。昔は、Windowsのメモ帳がUTF-8のファイルの先頭に付けるBOM（3バイトの目印）でも、同じことが起きた
- だから、**PHPだけのファイルは `?>` を書かない**（PHPの公式の書き方の決まり PSR-12 でも、そう決めている）。閉じなければ、ファイルの最後までPHPのコードなので、後ろに改行があっても出力されない
- 実験の途中で、もう1つ見つけた: コメントに `// 最後に ?> を書き…` と書いたら、**`//` のコメントの途中でも `?>` でPHPのコードが終わり**、残りの文字が画面に出た。1行のコメント（`//`・`#`）は、行の終わりか `?>` のどちらか早い方で終わる決まり

**問3. 投稿が10万件になったら、どこが困るか**

- 困る場所は、DBだけではなく、順に4つある
  1. **DB**: 10万件を読んで、`ORDER BY id DESC` で並べる。`id` は主キーなので並べる手間は少ないが、全部読むことに変わりはない
  2. **PHPのメモリ**: `fetchAll()` は、10万件を全部PHPの配列にしてから返す。1つのリクエストが使えるメモリは `memory_limit = 128M`（ステップ1）なので、大きくなると `Allowed memory size exhausted` で止まる。preforkでは、その子プロセスが1つのリクエストにかかりきりになる
  3. **送る量**: 10万件分のHTMLは数十MBになり、送るのに時間がかかる
  4. **ブラウザ**: 数十MBのHTMLを表示しようとして、固まる
- 直し方は「一度に全部出さない」（ページング）。ステップ6で、実際に10万件を入れて測る

## ステップ4: 書く（2026-10-14）

`bbs.php` の上の方に、POSTの処理を足した。決まりはday15と同じ（本文は1〜500文字、名前は30文字まで、名前が空なら「名無しさん」、10,000バイトを超えたら413、投稿の後は303でリダイレクト）。削除キーは `password_hash` で保存した（中身はステップ8）。削除のフォームは、ステップ8まで501（まだ作っていない）を返す。CSRFの対策（day15ではOriginヘッダーで断った）も、ステップ8でトークンを使って入れる。

### 1つのPOSTが通る道筋

1. **PHPがスクリプトの前に**: 本文を読み、`&`・`=` で分け、`+` と `%XX` を戻して `$_POST` に入れる（ステップ1）。`post_max_size`（8M）を超えていたら、`$_POST` を空にする
2. `$_SERVER['REQUEST_METHOD'] === 'POST'` なら投稿の処理へ。`CONTENT_LENGTH` が10,000を超えていたら413
3. `form_string()` で値を取り出す。**文字列でなければ空にする**（下の「配列で送られる」）
4. `strip()` で前後の空白を取る（**全角の空白も**）。名前が空なら「名無しさん」。本文の改行（`\r\n`）を `\n` にそろえる
5. 検証: UTF-8として正しいか（`mb_check_encoding`）、本文が空でないか、文字数（`mb_strlen`）。だめなら `error_page()` で400と理由の一覧を返し、`exit` する
6. `password_hash` で削除キーをハッシュにする（空なら空のまま = 消せない投稿）
7. `prepare` → `execute` で `INSERT`。値は `?` の場所に、SQLとは別に渡す（ステップ8のSQLインジェクションで詳しく）
8. `lastInsertId()` で、MySQLが振ったIDを受け取る
9. `header('Location: bbs.php#post-5', true, 303)` → `exit`

### day15の投稿の処理と比べて、消えたもの

| day15で自分で書いたもの | day16では |
|---|---|
| `CONTENT_LENGTH` の分だけ標準入力から読む | PHPが読む |
| `parse_form`（`&`・`=` で分け、`+` と `%XX` を戻し、UTF-8の文字にする。16行） | PHPが `$_POST` に入れる |
| `flock` でロックしてから、最後のIDを読んで1を足す | `AUTO_INCREMENT`。ロックはMySQLの中で行われる |
| ファイルに追記する（区切り文字・改行を `\n` に置き換えてから） | `INSERT` 1つ。値はそのまま渡せる |
| `Status: 303 See Other` と `Location:` を文字列で書く | `header('Location: …', true, 303)` |
| `Status: 400 Bad Request` を文字列で書く | `http_response_code(400)` |
| ソルトを `/dev/urandom` から作り、SHA-512の `crypt` でハッシュにする（`hash_key`） | `password_hash` 1行（ステップ8） |

**同時に100件投稿する**（day15のステップ4と同じ、`xargs -P 20` で20件ずつ）: 100件とも303で、IDは7〜106に**重ならずに**入った。ロックのコードは1行も書いていない。day15では、ロックなしだと100件中1件、IDが重なった。

### 新しく自分で守る必要が出たもの

day15で `parse_form` を自分で書いていた時には、自分のコードの中で決まっていたことが、PHPに任せたことで見えなくなった。`public/lab/unguarded.php` で、守りを外すとどうなるかを確かめた。

| 守り | 外すと |
|---|---|
| **文字列かを確かめる**（`form_string` の `is_string`） | `body[]=x` と送ると、`$_POST['body']` は**配列**になる（ステップ1。PHP独自の決まり）。そのまま `trim()` に渡すと `TypeError: trim(): Argument #1 ($string) must be of type string, array given` で止まり、画面にエラーとファイルの場所が出た（状態コードは200）。day15の `parse_form` は、いつも文字列を返していた |
| **UTF-8として正しいかを確かめる**（`mb_check_encoding`） | PHPは、届いたバイトをそのまま `$_POST` に入れる。`%FF`（UTF-8にないバイト）を入れて `INSERT` すると、MySQLが `Incorrect string value: '\xFF'` で断り、`PDOException` で止まった。day15では、`decode('UTF-8', …)` が正しくないバイトを置き換え文字（�）にしていた |
| **全角の空白を取る**（`preg_replace` の `/u`） | PHPの `trim()` は、半角の空白・タブ・改行しか取らない。`　全角の空白　` はそのまま残った。正規表現の `\s` も、`/u`（UTF-8として扱う）を付けないと全角の空白に当たらない。day15のPerlは、`use utf8` と `decode` の後だったので、`\s` が全角の空白に当たっていた |
| **文字で数える**（`mb_strlen`） | `strlen("あいう🍣")` は13（バイト）、`mb_strlen` は4（文字）。`strlen` で500までにすると、日本語では170文字くらいで断ってしまう。`mb_` は multibyte（1文字が複数バイト）の意味で、日本語の利用者のために後から足された関数の印 |
| **`header('Location')` の後の `exit`** | `exit` がないと、303を返した**後も、スクリプトは最後まで動き続けた**。`header()` は「ヘッダーを予約する」だけで、処理を止めない。ブラウザはリダイレクトするので画面では気づかないが、後ろに「投稿を表示する」「ログに書く」などの処理があれば、それも動く。権限の確認の後でリダイレクトしているなら、確認をすり抜けることになる |

- PHPは、「よくあることを短く書ける」代わりに、**入力の形・文字コードを確かめるのは、書く人に任せている**。day15では、全部を自分で書いたので、何を確かめているかが自分のコードに見えていた
- `lastInsertId()` は「**この接続で**最後に入れた行のID」を返す。同時に100件入れても、ほかの子プロセス（別の接続）が入れたIDと混ざらない。day15で、ファイルの最後のIDを読んでいたのとは、仕組みが違う

### 寄り道: 確かめる側の `mysql` コマンドで、ステップ2の罠を踏んだ

同時に投稿した100件を、`mysql` コマンドで `WHERE name = '同時'` と数えたら **0件**だった。`--default-character-set=utf8mb4` を付け忘れ、latin1の接続で `'同時'` を送ったため、別の文字列として比べていた。付け直すと100件だった。**接続の文字コードの食い違いは、書く時だけでなく、検索する時にも、何のエラーも出さずに結果を変える**。

### 問い

**問1. 100件を消して6件になった後、次のIDは7か107か**

- 確かめたこと: `information_schema.TABLES` の `AUTO_INCREMENT`（次に振る番号）は107で、投稿すると107になった。さらに2つ試した
  - **消して、MySQLを再起動してから投稿**: 108。再起動しても番号は戻らない。MySQL 8.0 より前のInnoDBは、次の番号をメモリにしか持っておらず、再起動すると「今ある最大のID + 1」から数え直していた。そのため、一番新しい投稿を消して再起動すると、**同じIDが使い回されていた**（day15の、一番新しい投稿を消すとIDが使い回される問題と同じ）。8.0 から、次の番号をredoログに書いて残すようになった
  - **入れてから `ROLLBACK` した後に投稿**: 110（109が飛んだ）。番号は、入れようとした時点で配られ、取り消しても返されない。返すことにすると、同時に入れている別の人と番号の取り合いになり、待たせる必要が出るため。**IDは「重ならない」ことだけが約束で、「すき間なく続く」ことは約束されていない**。請求書の番号のように、すき間があってはいけない番号には使えない

**問2. `lastInsertId()` の代わりに `SELECT MAX(id)` を使うと、何が困るか**

- Aさんが107を入れ、そのすぐ後にBさんが108を入れてから、Aさんが `MAX(id)` を読むと108が返り、Aさんは**Bさんの投稿へリダイレクトされる**。day15で、ファイルの最後のIDを読んでからIDを決めていたのと同じ種類の問題（読んでから使うまでの間に、ほかの人が割り込む）
- `lastInsertId()` は、**この接続で**最後に入れたIDを、MySQLが接続ごとに覚えておいて返す（SQLでは `LAST_INSERT_ID()`）。preforkでは、子プロセスごとに別の接続なので、ほかの人の投稿と混ざらない
- day14のPostgreSQLでは、`INSERT … RETURNING id` で、入れた行の値をその場で返してもらえた。MySQLには `RETURNING` がない（MySQLの分家のMariaDBにはある）

**問3. `exit` を書き忘れて、裏で処理が動き続けると、何が困るか**

- リダイレクトした後の本文は、ブラウザが表示しないので、そこでエラーが出ても利用者にも開発者にも見えない。スクリプトは最後まで動いて終わるので、リクエストは解放される
- **一番困るのは、権限の確認をすり抜けること**。`public/lab/admin_noexit.php`（管理者でなければログイン画面へリダイレクトする管理画面。`exit` を書き忘れた）で確かめた
  - ブラウザと同じくリダイレクトについていくと、ログイン画面に移るだけで、気づけない
  - リダイレクトについていかない `curl` で見ると、**302の本文に、管理画面の中身（会員のメールアドレスの一覧）がそのまま入っていた**。302は「別の場所へ行って」という意味でしかなく、本文を送ってはいけない決まりはない
  - サーバーのログにも「管理画面の処理が動いた（is_admin=false）」と残った。表示だけでなく、削除・更新などの処理も、管理者でない人のリクエストで動く
- ほかに、リダイレクトの後に別の処理（2回目の `INSERT`、メールの送信）があると、それも動く

### 寄り道: `if ($errors)`

検証の最後の `if ($errors)` は、配列をそのまま条件にしている。PHPでは、**空の配列は false、1つでも入っていれば true** として扱う（ほかに、`0`・`""`・`"0"`・`null` も false）。`if (count($errors) > 0)` と同じ意味。`"0"`（文字の0）まで false になるのはPHP独特で、フォームから届いた `"0"` を `if ($value)` で確かめると「空」と間違える

## ステップ5: いつ何が起きるか（サーバーの起動・プロセス・リクエスト）（2026-10-14）

PHPにAPCu（子プロセスの間で共有するメモリに、値を置く拡張。5.1.28）を足した。`public/step5/lifecycle.php` は、1回のリクエストで次をまとめて表示する: 受けた子のPID、置き場所ごとのカウンター（グローバル変数・APCu（子ごと・全体）・セッション）、DBの接続の番号（普通の接続と、持続的な接続 `PDO::ATTR_PERSISTENT`）。

### 3つの層

```
サーバーの起動時（1回）        Apacheの親（root）が設定を読み、mod_php を読み込む。
                              PHPは php.ini を読み、拡張を準備し、OPcache・APCu の共有メモリを用意する
   │ fork
   ▼
子プロセスの起動時（子ごとに1回）  親のコピーとして子（www-data）ができる。親が読んだものは、コピーせずに共有したまま始まる
   │                              持続的なDBの接続は、子の中で最初に使った時につながり、子が終わるまで残る
   ▼
リクエストごと（毎回）          $_GET・$_POST などを作る → スクリプトを読む（OPcacheにあれば使い回す）→ 実行
                              → 終わったら、変数・普通のDBの接続・開いたファイルを全部捨て、セッションを書き戻す
```

PHPの中では、この層の始まりと終わりを MINIT / MSHUTDOWN（モジュール = サーバーの起動・終了）、RINIT / RSHUTDOWN（リクエストの始まり・終わり）と呼ぶ。拡張は、それぞれの時に呼ばれる関数を持っている。

### リクエストをまたいで、何が残るか

同じCookieで12回続けて開いた（子は5つ）。

| 置き場所 | 結果 | いつ消えるか |
|---|---|---|
| グローバル変数・`static` 変数 | 毎回1 | リクエストの終わり（ステップ1の問3） |
| APCu（キーを子のPIDごとに分けた） | 子ごとに 1 → 2 → 3 | Apacheの再起動（`graceful` を含む） |
| APCu（全体で1つのキー） | 子をまたいで 1 → 12 | 同上。子が作り直されても消えない（下の `MaxConnectionsPerChild`） |
| セッション | このCookieで 1 → 12 | Cookieを持たないブラウザからは見えない（Cookieなしで開くと1）。Apacheを `graceful` しても、コンテナを再起動しても残った（`/tmp/sess_…` のファイル。中身は `count|i:12;`）。コンテナを作り直すと消える |
| 普通のDBの接続 | 毎回違う番号（137・139・141…） | リクエストの終わりに閉じる |
| 持続的なDBの接続 | 子ごとに同じ番号（PID 18はいつも138） | 子が終わる時。MySQLの `PROCESSLIST` には、子の数（5つ）だけ `bbs_app` の接続が `Sleep` で残っていた |

- 持続的な接続は「つなぐ手間」を省けるが、**子の数だけMySQLの接続を持ち続ける**。`MaxRequestWorkers`（150）まで子が増えれば、150本。MySQLの `max_connections`（既定151）にすぐ届く（ステップ10）
- 前のリクエストが、トランザクションの途中やロックを取ったままエラーで終わると、持続的な接続にはその状態が残り、次の人のリクエストに引き継がれうる。PHPの変数は捨てても、MySQLの側の状態は捨てられない

### サーバーの起動時（1回）: `php.ini` は再起動するまで効かない

- コンテナの中の `php.ini` の `memory_limit` を128Mから256Mに書き換えた。**書き換えた直後は5回とも128Mのまま**。PHPは、`php.ini` をサーバーの起動時（親）に1回だけ読み、子はそれを引き継いでいるため
- `apachectl graceful`（今のリクエストを終えた子から順に、作り直す再起動）の後は256M。親のPIDは1のまま、子は17〜21から65〜69に入れ替わった。**APCuは空に戻り**（全体のカウンターが1から）、持続的な接続も新しい子のものに入れ替わった。セッションは残った
- day15のCGIでは、スクリプトを書き換えると次のリクエストからすぐ効いた（毎回起動するため）。PHPのスクリプト（`.php`）も書き換えるとすぐ効くが、`php.ini` とApacheの設定は再起動が要る。どれが「いつ読まれるか」で決まる

### 子プロセスの起動時: fork と、作り直し

- `MaxConnectionsPerChild` を3にして `graceful` すると、5つの子（44〜48）は、それぞれ3回受け持った後に終わり、親が新しい子（49・50…）を作った。新しい子のAPCuの「この子」は1から数え直したが、「全体」は16・17…と続いた。APCuのメモリは、親がサーバーの起動時に用意し、子はそれを共有しているだけなので、子が入れ替わっても消えない
- 決まった回数で子を作り直すのは、PHPの拡張やライブラリが少しずつメモリを漏らしても、**プロセスごと捨てて片付ける**ため。今の既定（0 = 作り直さない）でも、Apacheが子を減らす時（`MaxSpareServers` を超えた時）に入れ替わる
- **子のメモリの大半は、親と共有している**: 子の中から `/proc/self/smaps_rollup` を読むと（外の `root` からは読めなかった。Apacheは、子を `www-data` に切り替える時に、外からのぞけない印を付ける）、`Rss`（見かけのメモリ）は約20 MBだが、**子だけが持っているのは0.6〜0.9 MB**、残りの約19.7 MBは親や兄弟と共有していた。forkした子は、親のメモリをコピーせずに共有したまま始まり、書き換えた所だけを自分用にコピーする（コピーオンライト）。ステップ1の「1つ約17 MB」は、共有の分まで数えた見かけの数字だった。共有の分を人数で割った `Pss` は約4 MB

### リクエストごと: 終わりの順番

`public/step5/shutdown.php`: スクリプトの終わりに呼ぶ関数（`register_shutdown_function`）と、オブジェクトが捨てられる時に呼ばれる関数（デストラクタ `__destruct`）を用意した。

- 普通に終わった時: 本体 → スクリプトの最後の行 → `register_shutdown_function` → デストラクタ
- 途中で `exit` した時: 本体 → `register_shutdown_function` → デストラクタ。**`exit` しても、終わりの処理は動く**。ステップ4の「`exit` を書き忘れた」のとは逆に、`exit` は「ここから先の本体を動かさない」だけで、片付けは飛ばさない
- この後で、PHPはセッションを書き戻し、変数を全部捨てる

### セッションは、リクエストの間ロックされる

`public/step5/session_sleep.php`（`session_start()` してから2秒待つ）を、同時に2回開いた。

| 開き方 | かかった時間 |
|---|---|
| 同じCookieで同時に2回 | **4秒**（2つ目は、1つ目が終わるまで待たされた） |
| 同じCookieで、`session_write_close()` で先にロックを外す | 2秒 |
| Cookieなし（別々のセッション）で同時に2回 | 2秒 |

- PHPは、`session_start()` でセッションのファイルをロックし、リクエストの終わりまで外さない。同じ人が、重いページを開いたまま別のタブで開くと、2つ目は待たされる（同じ人の、セッションの書き換えがぶつからないように）
- セッションを読むだけのページでは、読んだらすぐ `session_write_close()` で外す

### ほかのスタックと並べる

| 層 | day15 CGI（Perl） | day16 mod_php | day14 Go |
|---|---|---|---|
| サーバーの起動時 | Apacheが設定を読む。Perlは何もしていない | Apacheの親が設定・`php.ini` を読み、拡張・OPcache・APCuを準備する | プログラムが起動し、`main` で設定を読み、DBの接続プールを作る |
| プロセス・処理の単位 | リクエストごとに新しいプロセス | 前もってforkした子プロセスを使い回す。1つの子は1度に1リクエスト | 1つのプロセスの中で、リクエストごとにゴルーチン（軽い処理の流れ）を作る |
| リクエストごとにやり直すこと | Perlの起動・モジュールの読み込み・解釈・実行（準備だけで約11 ms） | `$_GET` などを作り、スクリプトを実行し、終わったら変数を全部捨てる（コンパイルはOPcacheが省く） | ハンドラーの関数を呼ぶだけ |
| リクエストをまたいで残るもの | ファイルだけ | APCu・持続的な接続・セッションのファイル・OPcache（明示したものだけ） | グローバル変数・接続プールなど、メモリの中のものは全部 |
| 共有による事故 | 起きない | 起きない（共有するには、わざとAPCuなどに置く） | 起きうる（データ競合。ステップ1の問3） |
| DBの接続 | 毎回つないで切る | 毎回つないで切る。持続的な接続なら、子ごとに1本 | プールの接続を、リクエストごとに借りて返す |
| 設定を変えた時 | 次のリクエストから | Apacheの再起動（`graceful`） | プログラムの再起動 |

### 寄り道: 署名したトークンで「サーバーでは覚えない」

問3の直し方の(3)（署名したCookieやトークンに入れて、毎回ブラウザに持ってきてもらう）を、`public/lab/signed_cookie.php` で最小限に作った（JWTと同じ考え方。コマンドラインで動かす）。

- 発行: 中身（`{"user":"alice","role":"member","exp":…}`）をBase64にし、**中身と、サーバーだけが知っている鍵から作った署名**（HMAC-SHA256）を `.` でつなぐ
- 受け取った時は、**署名を作り直して一致するか → 期限（`exp`）が切れていないか**を確かめ、通った時だけ中身を信じて使う。サーバーは何も覚えていなくても、「自分が発行して、書き換えられていない」ことが分かる

| 試したこと | 結果 |
|---|---|
| そのまま確かめる | 中身が返る |
| 利用者が中身を `role: admin` に書き換えて送る | 拒否（署名が合わない。鍵を知らないと、書き換えた中身に合う署名を作れない） |
| 期限切れ | 拒否 |
| 鍵なしで中身を読む | **読めた**。Base64は暗号ではなく、ただの書き換え |

- **署名は「書き換えを見抜く」もので、「隠す」ものではない**。パスワードや個人情報は入れない（隠すなら暗号化する。JWTにもJWEという暗号化の形がある）
- 署名の比べ方は `hash_equals`（かかる時間が、どこまで一致したかで変わらない比べ方）。`===` だと、一致した文字数によって比べる時間がわずかに変わり、それを手がかりに署名を1文字ずつ当てられる恐れがある
- サーバーで覚えない代わりに、**発行したものを途中で取り消せない**。ログアウトした・権限を外した人のトークンも、期限までは通る。取り消したいなら「取り消したトークンの一覧」をサーバーに持つことになり、結局どこかで覚える必要が出る。そのため、期限を短く（数分〜1時間）して、更新用のトークンで発行し直す形が多い（アイデアメモの「認証・認可」の案）

### 問い

**問1. APCuにログインした人の名前を入れて、「ログイン中の人」を表せるか**

- もう少し正確には、APCuは**子プロセスごとではなく、サーバー全体で1つ**（全体のカウンターが子をまたいで増えたように）。`apcu_store('login', 'alice')` は、どの子・どの人のリクエストからも同じ値が見える。Aさんがログインした後にBさんがログインすると上書きされ、Cさん（ログインしていない人）からも「alice」が見える
- 人ごとに分けるには、**リクエストが誰から来たかを見分ける手がかり**が要る。それがCookieで、Cookieの値（セッションID）ごとに置き場所を分けたものがセッション。APCuでも、キーにセッションIDを入れれば人ごとに分けられるが、それはセッションを自分で作り直していることになる。さらに、APCuはApacheの再起動で消え、サーバーが2台になると共有できない（問3）

**問2. 持続的な接続で、前のリクエストがトランザクションの途中でエラーになったら、次の人に何が起きるか**

- 確かめると、**今のPHPのPDOは、トランザクションは片付けていた**。ただし、**接続に付いた状態は残っていた**。`public/step5/persistent_leak.php` で、持続的な接続でトランザクションを始めて `INSERT` し、`COMMIT` せずに例外で止めた。その後、同じ子プロセス（同じ接続の番号）に当たるまで開き直した
  - PDOの `beginTransaction()` で始めた時も、SQLの `START TRANSACTION` で始めた時（PDOのコードからは見えない始め方）も、**次の人の接続からは途中の行が見えず、rootから見ても確定していなかった**。次の人が自分の行を `COMMIT` しても、前の人の行は入らなかった。PDOは、リクエストの終わりに、持続的な接続でトランザクションが続いていれば `ROLLBACK` する（MySQLが返す「トランザクションの途中」の印を見ている）
  - 一方、**前の人が `SET @secret = '前の人の値'` で接続に付けた変数は、次の人のリクエストでそのまま読めた**。接続ごとの状態（`@` で始まる変数、`SET SESSION` で変えた `sql_mode`・`time_zone`、一時テーブル、`GET_LOCK` で取った名前付きのロック）は、接続を閉じない限り残る。持続的な接続では、それが次の人に引き継がれる
- **失敗していなくても残る**（`public/step5/persistent_ok.php`）: 持続的な接続で `SET @user = 'alice'`・`SET SESSION time_zone = '+09:00'`・`GET_LOCK('nightly-job', 0)`（`RELEASE_LOCK` を忘れた）をして、**エラーなく普通に終わった**。その後、同じ子プロセス（同じ接続）を開くと、`@user='alice'`・`time_zone=+09:00` のままで、ロックも接続567が持ったままだった。ほかの接続から同じ名前のロックを取ろうとしても、1秒待って取れなかった。ロックは、Apacheを `graceful` して子（と接続）が終わるまで外れなかった
  - PDOがリクエストの終わりに片付けるのは**トランザクションだけ**。接続ごとの状態は、成功・失敗に関係なく、接続を閉じるまで残る。普通の接続は、リクエストの終わりに閉じるので残らない
  - 状態を付けていない5つの子の接続では、どれも空だった。つまり**どの子に当たったかで、見える状態が変わる**。たまにしか起きない不具合になり、再現しにくい
  - 権限を絞っていたので、一時テーブル（`CREATE TEMPORARY TABLE`）は `Access denied` で作れなかった（`bbs_app` に `CREATE TEMPORARY TABLES` の権限を渡していない）。ただし、作れなかったのは3つ目の文で、その前の `SET` の2つは、その接続に残った。最初に試した時の失敗で、PID 77の接続にも `alice` が残っていた
  - MySQLには、接続を初期化する命令（`COM_RESET_CONNECTION`）があるが、PDOからは呼べない。持続的な接続を使うなら、接続ごとの状態を使わないようにする
- 持続的な接続を使うなら、「前のリクエストが何を残したか分からない接続」を受け取る前提で書く必要がある。普通の接続なら、リクエストの終わりに閉じるので、この心配がない。day14のGoの接続プールも同じく接続を使い回すので、同じ注意が要る（プールの道具の中には、返す時に接続を初期化するものもある）

**問3. day14のGoで、APCuやセッションに当たるものはどこか。Goのサーバーを2台に増やしたら何が困るか**

  - **APCuに当たるもの**: Goのプログラムのメモリそのもの（グローバル変数や、構造体に持たせた `map`）。Goは、何もしなくてもリクエストをまたいで残るので、APCuのような拡張が要らない。その代わり、同時に書き換えるなら `sync.Mutex` などで守る（ステップ1の問3）
  - **セッションに当たるもの**: Goの標準にはない。Cookieを読み書きする部品だけがあり、セッションは、Cookieの中に署名した値を入れる・DBやRedisに置く、などを自分で選ぶ（ライブラリ: gorilla/sessions など）。day14のAPIには、ログインがないのでセッションもない
  - **2台に増やすと**: 1台目のメモリに覚えたことを、2台目は知らない。ロードバランサーが毎回同じサーバーに振り分ける保証はないので、さっき覚えたはずのことを忘れたように見える。これはPHPでも同じで、**今のday16のセッションも、各サーバーの `/tmp` のファイル**なので、2台になると、1台目でログインした人が2台目では「ログインしていない」になる
  - 直し方は、(1) 同じ人を同じサーバーに振り分け続ける（スティッキーセッション。そのサーバーが落ちると忘れる）、(2) 覚えておくものを、全サーバーから見える場所（Redis・DB）に置く、(3) 覚えておかない（署名したCookieやトークンに入れて、毎回ブラウザに持ってきてもらう）。(2)と(3)が今の主流で、サーバー自身は何も覚えていない（ステートレス）形にしておくと、台数を自由に増やせる

## ステップ6: ページングとインデックス（2026-10-14）

投稿を10万件に増やした（root で、DBの中で数を1から10万まで作り、そのまま `INSERT … SELECT`。0.7秒）。名前は5種類、日時は2026-01-01から2分ずつ。

### 全部を表示すると

ステップ3の `bbs.php`（全件を `fetchAll` して全部表示する）のまま開いた。

- HTMLが **19.6 MB**、手元で0.35秒。手元なので速いが、回線を通すと数秒〜数十秒かかり、ブラウザは19.6 MBのHTMLを表示しようとして固まる
- PHPのメモリは **73 MB**（`public/step6/mem.php`。上限の `memory_limit = 128M` の半分以上）。20万件に近づくと上限に届き、`Allowed memory size exhausted` で止まる
- ステップ3の問3の4つの場所（DB・PHPのメモリ・送る量・ブラウザ）が、全部重くなった

### `EXPLAIN`（MySQLが、SQLをどう実行するつもりか）

MySQL 9.7 の `EXPLAIN` は、既定で木の形で出る（内側 = 下の行から先に動く）。`EXPLAIN ANALYZE` は実際に動かして、かかった時間と読んだ行の数を付ける。`FORMAT=TRADITIONAL` を付けると、昔からの表の形（`type`・`key`・`rows`・`Extra`）で出る。

| SQL | インデックスなし | インデックスあり |
|---|---|---|
| `ORDER BY id DESC LIMIT 20`（今の一覧） | 主キーを後ろから20件たどるだけ（`Index scan on posts using PRIMARY (reverse)`）。0.03 ms | （主キーは最初からある） |
| `ORDER BY created_at DESC LIMIT 20` | 10万件を全部読み（`Table scan`）、並べ替える（`Sort`）。**40 ms** | `idx_created_at` を後ろから20件たどる。**0.9 ms** |
| `WHERE name = '寿司'`（1件しかない名前） | 10万件を読んで1件に絞る（`Table scan` → `Filter`）。**17.8 ms** | `idx_name` で1件を引く（`Index lookup`、`type = ref`）。**0.017 ms** |

- インデックスは、列の値の順に並べた別の表（B+木）。辞書の索引と同じで、全部のページをめくらずに目当ての所へ飛べる。その代わり、`INSERT` のたびにインデックスも書き換えるので、書き込みは少し遅くなり、場所も取る
- インデックスは root で `ALTER TABLE posts ADD INDEX …` して足した（`db/init/02_indexes.sql` にも書いた）。`bbs_app` には `INDEX`・`ALTER` の権限がないので、アプリからは足せない（ステップ2）
- `SHOW INDEX` の「値の種類の数」（cardinality）は、`idx_created_at` が約10万、`idx_name` は**7**（名前は5種類 + 最初からあった数件）。値の種類が少ない列（性別・状態など）のインデックスは、絞り込みにあまり効かない
- `SELECT id, name … WHERE name = '寿司'` のように、`name` と `id` だけを選ぶと、`Extra` に **`Using index`** と出た。インデックスだけで答えが出て、テーブルの本体を読みに行かずに済んだという意味（カバリングインデックス）

### InnoDBは、データを主キーの順に並べて持っている

- InnoDBのテーブルの本体は、**主キー（`id`）のB+木そのもの**（クラスタインデックス）。行のデータは、主キーの順に並んで、木の葉に入っている。そのため、`ORDER BY id` や `WHERE id < 27` は、本体をそのままたどるだけで速い
- ほかのインデックス（セカンダリインデックス）には、「列の値 + 主キー」だけが入っている。`idx_name` で `寿司` を見つけたら、そこに書いてある主キーで、もう一度本体の木を引いて、残りの列を読む。`id` と `name` だけなら、2回目が要らない（上の `Using index`）
- day14のPostgreSQLは、本体（ヒープ）は入れた順に置くだけで、主キーも含めて全部のインデックスが「行の場所」を指す。主キーの順に並べて持つのは、MySQL（InnoDB）・SQL Serverのクラスタインデックスの特徴（会社のSQL Serverも、主キーが既定でクラスタインデックスになる）

### 深いページ（`OFFSET`）は遅い。キーセットページングは速い

`ORDER BY id DESC LIMIT 20 OFFSET n` を `EXPLAIN ANALYZE` した。

| 読み方 | 読んだ行の数 | 時間 |
|---|---|---|
| `OFFSET 0` | 20 | 0.03 ms |
| `OFFSET 1000` | 1,020 | 0.3 ms |
| `OFFSET 50000` | 50,020 | 15.7 ms |
| `OFFSET 99980`（一番深いページ） | 100,000 | 23.2 ms |
| キーセット `WHERE id < 27 ORDER BY id DESC LIMIT 20`（一番深いページ） | 6 | **0.04 ms** |

- `OFFSET` は「n件読み飛ばす」なので、飛ばす分も1件ずつたどる。ページが深いほど遅い
- キーセットページングは、「前のページの最後のID」より小さいものから読む。主キーの木で、そのIDの所へ直接飛べるので、どのページでも速い。その代わり「37ページ目へ飛ぶ」はできず、「次へ」「前へ」だけになる。また、ページの途中で新しい投稿が入っても、ずれたり重なったりしない（`OFFSET` では、新しい投稿が入ると、次のページの先頭に、前のページで見た投稿がもう一度出る）
- 全部で何ページかを出すための `COUNT(*)` も、毎回12 msかかった。InnoDBは、テーブルの行の数を持っていない（同時に動いているトランザクションごとに、見えている行の数が違うため）ので、数えるたびに全部たどる。昔のMyISAMは行の数を持っていて、すぐ返せた（ステップ7）
- `SHOW TABLE STATUS` の `Rows` は、10万件入れた直後も7のままだった。これは**見積もり**で、MySQLが少しずつ見本を取って更新する。`ANALYZE TABLE` で更新すると99,245（本当は100,006）。`EXPLAIN` の `rows` もこの見積もりから出ている

`bbs.php` を、**キーセットで20件ずつ**表示する形にした（`?before=ID`。21件読んで、21件目があれば「古い投稿へ」のリンクを出す）。件数（`COUNT(*)`）の表示はやめた。

| ページ | 時間 | 大きさ |
|---|---|---|
| 最新（全件を表示していた時） | 0.35秒 | 19.6 MB |
| 最新（20件ずつ） | 0.016秒 | 4.8 KB |
| `?before=50000`（真ん中） | 0.004秒 | 4.8 KB |
| `?before=27`（一番古い。6件、「古い投稿へ」なし） | 0.004秒 | 1.6 KB |
| `?before=abc`（数字でない） | 最新と同じ（`filter_input` で数字でなければ無視） | |

### スロークエリログ

- `SET GLOBAL slow_query_log = ON`・`long_query_time = 0.05`（50 msより長いSQL）・`log_queries_not_using_indexes = ON`（インデックスを使わないSQLも）・`log_output = 'TABLE'`（ファイルではなく `mysql.slow_log` に。ステップ2の寄り道のCSVエンジンのテーブル）。`SET GLOBAL` は再起動で消える（残すなら `SET PERSIST` か `my.cnf`）
- インデックスを作る前の `ORDER BY created_at`・`WHERE name = '寿司'` は、10万件を読んだ（`rows_examined = 100006`）として残った
- **アプリからの全件表示と `OFFSET 99980` は、50 msでは残らなかった**。MySQLの中では、全件表示が46.8 ms（PHPで測った82〜91 msには、結果を受け取る時間も入る）、`OFFSET 99980` が14 msで、しきい値より短かった。どちらも主キーのインデックスをたどっているので、「インデックスを使わない」の判定にも当たらなかった
- しきい値を10 msに下げると、2つとも残った。`OFFSET 99980` は **`rows_sent = 20`・`rows_examined = 100000`**。返した行に比べて読んだ行がずっと多いSQLは、直す候補になる。時間だけでなく、この比を見る
- スロークエリログは、決めたしきい値を超えたものしか拾わない。「今は速いが、件数が増えると遅くなるSQL」は、件数が少ないうちは残らないので、`EXPLAIN` で読み方（`Table scan`・`Sort`・読む行の数）を見ておく方が早く気づける

### 統計情報とオプティマイザ

MySQLの中で、SQLの読み方を決める部分をオプティマイザと呼ぶ。オプティマイザは、表の行の数・値の種類の数などの**統計情報**から、読み方ごとの費用（読むページの数などから出す点数。小さいほど速いと判断する）を見積もって、一番安いものを選ぶ。

**統計の持ち方**

| 設定 | 値 | 意味 |
|---|---|---|
| `innodb_stats_persistent` | ON | 統計を `mysql.innodb_table_stats`・`mysql.innodb_index_stats` に保存し、再起動しても残す |
| `innodb_stats_persistent_sample_pages` | 20 | 統計を取る時に、**20ページだけ見本を取る**（全部は数えない） |
| `innodb_stats_auto_recalc` | ON | 行の10%以上が変わったら、裏で取り直す |
| `eq_range_index_dive_limit` | 200 | `WHERE name = …`・`IN (…)` の値が200個までなら、SQLを動かす前にインデックスを実際にのぞいて、行の数を数え直す（インデックスダイブ） |

- `posts` の統計: 行の数（`n_rows`）は99,245（本当は100,006）。`idx_name` の値の種類（`n_diff_pfx01`）は7（本当は8）。`idx_created_at` の値の種類は100,710（本当の行の数より多い）。どれも見本から引き延ばした見積もり
- `idx_name` の統計には `n_diff_pfx02`（name,id の組の種類）もあった。セカンダリインデックスの後ろに主キーが付いていること（クラスタインデックス）が、統計にも出ている
- `ANALYZE TABLE` は、この統計を取り直すだけで、データは読み直さない（20ページの見本なので一瞬で終わる）

**値の偏りと、読み方の選び方**

名前は、5つが約2万件ずつ、「寿司」などが1件ずつ。

- `name = '寿司'`: 見積もり1行（インデックスダイブで正確）。`idx_name` で1件を引く
- `name = '管理人'`: 見積もり38,354行（本当は20,001行。インデックスダイブでも約2倍ずれた）。それでも `idx_name` を選んだ。全件を読む形（`IGNORE INDEX (idx_name)` で強制）と3回ずつ比べると、インデックスが14〜16 ms、全件が19〜25 msで、選び方は合っていた
- `optimizer_trace`（オプティマイザが何を比べたかの記録。`SET optimizer_trace='enabled=on'` の後に `EXPLAIN` して、`information_schema.OPTIMIZER_TRACE` を読む）で `name = '管理人'` を見ると、3つの読み方を比べていた

| 読み方 | 見積もった行数 | 費用 | 選んだか |
|---|---|---|---|
| 全件を読む（`table_scan`） | 99,245 | 10,159 | 選ばない |
| `idx_name` で範囲を読む（`range`） | 38,354 | 13,424 | 選ばない（`"cause": "cost"`） |
| `idx_name` で同じ値を引く（`ref`） | 38,354 | **4,532** | **選んだ** |

- 記録には、インデックスのうちメモリ（バッファプール）に載っている割合（`in_memory: 0.0078`）も出ていた。メモリにあるかどうかも、費用の計算に入る（ステップ10）

**ヒストグラム**（インデックスのない列の、値の分布の統計）

名前のインデックスを外した写しの表 `h` で、`WHERE name = …` の見積もり（`EXPLAIN` の `filtered`。条件で残る割合）を見た。

| | `name = '寿司'`（本当は約0.001%） | `name = '管理人'`（本当は約20%） |
|---|---|---|
| ヒストグラムなし | 10%（どの値でも同じ決め打ち） | 10% |
| `ANALYZE TABLE h UPDATE HISTOGRAM ON name` の後 | 0.10% | **20.01%** |

- 値の種類が8つなので、値ごとに1つの箱を持つ形（`singleton`）になった。見本は全体の74%から取った
- `h` で「寿司」に絞ってから `posts` と結びつけるSQLでは、見積もりが9,920行 → 99行に変わったが、**読む順番は変わらなかった**。ヒストグラムは、複数の表を結びつける時に、どの表から読むかの判断を助けるためのもの。インデックスのある列には、インデックスダイブがあるので要らない

**統計が古いと**

統計の自動更新を止めた表（`STATS_AUTO_RECALC = 0`）に、6件入れて統計を取り、その後で10万件を足した（統計では6件・名前6種類のまま）。

- `WHERE name = '管理人' AND created_at >= …`: 古いままでも、取り直した後でも、見積もり36,028行・`idx_name` で同じ読み方。インデックスダイブで、SQLを動かす時にその場で数え直すため、古い統計を使わない
- 結合（`posts` の2行の名前で `s` を引く）: 1回の照合の見積もりが、古いままで16,668行（全体 ÷ 古い「6種類」）、取り直した後で19,840行（本当は10,001行）。見積もりはずれたが、読み方は変わらなかった。相手の値がSQLを動かすまで分からない結合では、インデックスダイブができず、統計の値の種類を使う
- **この大きさでは、統計が古いせいで遅い読み方を選ぶ場面は再現できなかった**。統計で困るのは、値の種類の見積もりがずれた結合で、どの表から読むかの判断を誤る時や、`IN (…)` の値が200個を超えてインデックスダイブをやめた時。表の行が大きく変わる処理（大量の `INSERT`・`DELETE`）の後は `ANALYZE TABLE` で取り直す

**統計を手で書き換えて、将来の件数を再現する**

- InnoDBの統計は、`mysql.innodb_table_stats`・`mysql.innodb_index_stats` という普通のテーブルなので、`UPDATE` で書き換えられる。書き換えた後に `FLUSH TABLE 表の名前` をすると、MySQLが読み直す（MySQLの説明書にも書かれているやり方）。自動で取り直されないように、その表は `STATS_AUTO_RECALC = 0` にしておく
- 1,000件だけの写しの表で、`WHERE created_at >= … ORDER BY id DESC LIMIT 20` を `EXPLAIN` した
  - 本当の統計（878行・10ページ）: 主キーを後ろからたどって、条件で絞る
  - 統計を「1,000万行・10万ページ」に書き換えた後（中身は1,000件のまま）: **`idx_created_at` で範囲を読んで並べ替える形に変わった**。全部をたどる費用が大きく見積もられたため
- 「件数が増えたら読み方が変わるか」を、データを本当に増やさずに確かめられる。ただし、インデックスダイブで数える部分（`idx_created_at` の範囲の279行）は、統計ではなく本当のデータから数えるので、そこは1,000件のままの値になる
- ヒストグラムも、`ANALYZE TABLE … UPDATE HISTOGRAM ON 列 USING DATA '…'` で、JSONを渡して入れられる（本番のヒストグラムを写して試す時に使う）
- 本番で手で書き換えたままにするのは勧められない。自動で取り直すのを止めることになり、データが変わっても統計が追いつかなくなる。試す時だけに使う

### 問い

**問1. キーセットで「日時の新しい順」にする時、`WHERE created_at < :before` だと何が困るか**

- **正しく取れない**。小さな表（id 3・4・5 が同じ 10:02:00）で、2件ずつのページにして確かめた
  - 1ページ目は id 6・5。2ページ目を `created_at < '10:02:00'` で読むと、id 2・1 になり、**id 4・3 が飛ばされて、どのページにも出ない**
  - `<=` にすると、2ページ目が id 5・4 になり、**id 5 が2回出る**
- 直し方: **同じ日時の中の順番を、重ならない列（`id`）で決める**。`ORDER BY created_at DESC, id DESC` にし、次のページは「日時と id の組」で比べる。組で比べると、id 4・3 → 2・1 と、飛ばさず重ならずに続いた
- ただし、MySQLで組の比べ方 `(created_at, id) < (:t, :id)` を書くと、10万件の `posts` では**インデックスで直接飛べず、後ろから57,546件たどった**（14 ms）。同じ意味の条件を書き開いた `created_at < :t OR (created_at = :t AND id < :id)` にすると、インデックスの範囲を直接読み、20件だけで0.08 msだった。書き方を変えると、同じ意味でも読み方が変わる（`EXPLAIN` で確かめる）
- `idx_created_at` だけで `(created_at, id)` の順に読めたのは、InnoDBのセカンダリインデックスには、主キーがいつも後ろに付いているため（クラスタインデックスの話）
- 今の `bbs.php` は `id` だけで並べているので、この問題はない（`id` は重ならない）

**問2. 全部の列にインデックスを作らないのはなぜか。掲示板ではどの列に作るか**

- 確かめたこと: インデックスの数を変えたテーブルに、同じ10万件を入れた

| 主キー以外のインデックス | 10万件の `INSERT` | インデックスの大きさ（本体は14.5 MB） |
|---|---|---|
| なし | 0.53秒 | 0 MB |
| 日時・名前の2つ | 0.71秒 | 4.0 MB |
| 日時・名前・本文・削除キーのハッシュの4つ | **1.2秒** | **23.2 MB**（本体より大きい） |

- 作らない理由は「意味がなくなる」ではなく、**書き込むたびに全部のインデックスを書き換えるので遅くなり、場所とメモリを取る**から。更新（`UPDATE`）がなくても、`INSERT` と `DELETE` のたびに書き換える。インデックスはメモリ（InnoDBのバッファプール）にも載るので、使わないインデックスが、よく使うデータをメモリから追い出す
- **削除キーのハッシュには、作っても役に立たない**。削除は `WHERE id = ?`（主キー）で投稿を探し、PHPの `password_verify` でハッシュと比べる（ステップ8）。`password_hash` は、同じキーでも毎回違うハッシュになる（ソルトのため）ので、「このハッシュの投稿を探す」という使い方自体ができない
- インデックスは、**実際に動かすSQLの `WHERE` と `ORDER BY` を見て**決める。今の掲示板で動くSQLは、一覧（`ORDER BY id DESC` と `WHERE id < ?`）と削除（`WHERE id = ?`）だけで、どちらも主キーで足りる。`idx_created_at` と `idx_name` は、ステップ6の実験のために作ったもので、今は使われていない
- 本文で探す機能を作るなら、`LIKE '%寿司%'` のように先頭が `%` の検索は、普通のインデックス（先頭から並べたもの）では探せない。MySQLの全文検索のインデックス（`FULLTEXT`。日本語は単語の区切りが空白でないので、2文字ずつに区切る `ngram`）を使う

**問3. `rows_examined` が大きいSQLの、インデックス以外の直し方**

- 今日の実験では、**SQLの書き方を変える**（`OFFSET` → キーセット、組の比べ方 → 書き開いた `OR`）だけで、読む行が10万件 → 20件になった
- **MySQLには、マテリアライズドビュー（結果を保存しておくビュー）がない**。PostgreSQL（day14）・SQL Server（インデックス付きビュー）にはある。MySQLでは、集計用のテーブルを自分で作り、day11のようなバッチか、トリガー（行を入れた時に動く処理）で更新する
- ほかに: 結果をとっておいて使い回す（ステップ5のAPCu・Redis）、要らない列を読まない（`SELECT *` をやめる。インデックスだけで答えられれば本体を読まずに済む）、1件ずつSQLを投げるのをまとめる（一覧の各行で別のSQLを投げる「N+1」をやめる）

## ステップ7: ストレージエンジンとトランザクション・ロック（2026-10-14）

実験は、`posts` の写しの表（InnoDB と MyISAM）で行い、終わったら消した。2つ・3つの接続を同時に動かす実験は、`mysql` コマンドを裏で動かし、それぞれが `NOW(6)`（マイクロ秒までの時刻）を出して、順番と待ち時間を見た。

### 用語

| 用語 | 意味 |
|---|---|
| トランザクション | 複数の変更を、まとめて確定する（`COMMIT`）か、まとめてなかったことにする（`ROLLBACK`）単位 |
| 分離レベル | 同時に動いているほかのトランザクションの変更が、自分からどこまで見えるかの決まり |
| 行のロック | 書き換えている行を、ほかのトランザクションに書き換えさせない。InnoDBは行ごと、MyISAMは表全体でロックする |
| デッドロック | 2つのトランザクションが、互いに相手の持っているロックを待って、どちらも進めなくなること |
| メタデータのロック（MDL） | 表の形（列・インデックス）を、使っている間に変えさせないためのロック。`SELECT` でも、トランザクションが終わるまで持ち続ける |

### 途中で失敗した時: InnoDB は取り消せる、MyISAM は残る

`public/step7/delete_tx.php`: 削除を「削除の記録の表に書く → 投稿を消す」の2つにし、`?fail=1` なら間で例外を投げる。`beginTransaction` → 2つの操作 → `commit`、例外なら `rollBack`。

| | 成功（id 2） | 間で失敗（id 3） |
|---|---|---|
| InnoDB | 記録2・投稿2が消えた | 「ROLLBACK した」。記録に3は**残らない**、投稿3も残る（何もなかったことになった） |
| MyISAM | 同じ | 「ROLLBACK した」と表示されたのに、**記録に3が残り、投稿3も残った**。「消した」記録があるのに投稿が消えていない、食い違った状態 |

- PHPにはエラーが返ってこなかった。`mysql` コマンドで同じことをすると、`ROLLBACK` の後に `Warning 1196: Some non-transactional changed tables couldn't be rolled back`（トランザクションに対応していない表の変更は、取り消せなかった）という**警告だけ**が出た
- MyISAMのファイルは、データ（`.MYD`）とインデックス（`.MYI`）が別。InnoDBは表ごとに1つ（`.ibd`）で、ほかにredoログ・undoログがある（ステップ2）。MyISAMには、取り消すための記録（undoログ）も、落ちた時にやり直すための記録（redoログ）もない
- 当時のLAMPの掲示板は、ほとんどがMyISAMだった。2つの表にまたがる処理を途中で失敗すると、食い違いがそのまま残り、手で直していた

### ロックの粒度: MyISAM は表全体、InnoDB は行

Aが2秒かかる読み取り（1行ごとに1秒 `SLEEP`）をしている間に、Bが投稿した。

| | Bの投稿 |
|---|---|
| InnoDB | Aの読み取りの最中に、**4 msで終わった** |
| MyISAM | Aの読み取りが終わるまで、**約1.5秒待たされた** |

- MyISAMは、読む時に表全体に「読んでいる」ロックをかけ、書く人を待たせる。アクセスの多い掲示板では、重い読み取り1つで投稿が全部止まった
- MyISAMには、表の途中に空きがなければ、読み取り中でも最後に足すことだけは許す仕組み（`concurrent_insert`）がある。今回は先に投稿2を消して途中に空きがあったので、働かなかった
- InnoDBは、読む人は書く人を待たせない。書き換えている最中の行を読む人には、undoログから書き換える前の値を見せる（MVCC。複数の版を持って、同時に読み書きさせる仕組み）
- `SELECT COUNT(*)`（10万件）: MyISAMは **0.004 ms**（`Rows fetched before execution`。SQLを動かす前に答えが出た。行の数を表の情報として持っている）、InnoDBは13.3 ms（ステップ6）。MyISAMが速かった数少ない所。InnoDBが行の数を持てないのは、MVCCで、トランザクションごとに見えている行の数が違うため

### 分離レベル: REPEATABLE READ と READ COMMITTED

Aがトランザクションの中で件数を2回数え、その間にBが投稿して確定した。

| Aの分離レベル | 1回目 | （Bが投稿して確定） | 2回目 |
|---|---|---|---|
| REPEATABLE READ（MySQLの既定） | 7 | 8件になった | **7**（Bの投稿は見えない） |
| READ COMMITTED（PostgreSQL・SQL Serverの既定） | 8 | 9件になった | **9**（見える） |

- REPEATABLE READ は、トランザクションの中で最初に読んだ時点の状態（スナップショット）を、最後まで見続ける。同じトランザクションの中で何回読んでも、同じ結果になる
- day14のPostgreSQLは READ COMMITTED で、1つのSQLごとに、その時点で確定しているものが見える。同じアプリをMySQLとPostgreSQLで動かすと、ここの違いで結果が変わりうる

### `SELECT … FOR UPDATE` と、すき間のロック

- **`FOR UPDATE`**: Aが `SELECT … WHERE id = 1 FOR UPDATE`（読んだ行を、確定するまでほかの人に書き換えさせない）をしている間、Bの**普通の読み取りは待たずに読めた**が、Bの `DELETE … WHERE id = 1` は、Aが確定するまで約1.5秒待たされた。「読んでから、その値を元に書き換える」間に、ほかの人に割り込ませないために使う（day15で、最後のIDを読んでから追記するまでを `flock` で守ったのと同じ目的）
  - 最初、本当に消さないように `DELETE … WHERE id = 1 AND 1 = 0` と書いたら、MySQLが「当てはまる行はない」と判断し、ロックを取りに行かずにすぐ終わった。消してから `ROLLBACK` する形でやり直した
- **すき間のロック**: Aが、まだ行のない範囲（`WHERE id > 1000000 FOR UPDATE`。0件）を押さえている間に、Bが投稿した

| Aの分離レベル | Bの投稿 |
|---|---|
| REPEATABLE READ | Aが確定するまで**約1.5秒待たされた** |
| READ COMMITTED | 待たずに2 msで終わった |

  - REPEATABLE READ では、「この範囲を読んだ」結果が変わらないように、行だけでなく、行と行のすき間（ここでは最後の行より後ろ全部）もロックする（ギャップロック・ネクストキーロック）。0件の範囲を押さえただけで、新しい投稿（IDが一番後ろに付く）が全部待たされた
  - MySQLを REPEATABLE READ のまま使うと、思ったより広くロックされて、待ちやデッドロックが増えることがある。そのため、READ COMMITTED に変えて使う現場も多い

### デッドロック

Aは id 1 → 3 の順に、Bは id 3 → 1 の順に `FOR UPDATE` した（1つ目を取ってから1秒待って、2つ目を取りに行く）。

- 2つ目を取りに行った瞬間に、MySQLが**Bを取り消し**（`ERROR 1213: Deadlock found when trying to get lock; try restarting transaction`）、Aは両方取れて進んだ。MySQLは、互いに待っていることに気づくと、片方（変更の少ない方）をすぐに取り消す
- 取り消された方は、トランザクションの最初からやり直す必要がある（エラーの文にも「try restarting transaction」とある）。アプリは、1213が返ったらやり直す処理を持つ。ロックを取る順番を、全部の処理でそろえる（いつも id の小さい順にする）と、起きにくくなる

### テーブルの変更（`ALTER TABLE`）で、全部が止まる

10万件の写しの表で、3つの接続を順に動かした。

1. A: `BEGIN` → `SELECT`（1行読むだけ）→ 確定せずに4秒置いておく
2. B（0.5秒後）: `ALTER TABLE … ADD COLUMN note …, ALGORITHM=INSTANT`（一瞬で終わるはずの、列を足す変更）
3. C（1秒後）: ただの `SELECT id … WHERE id = 3`

- 1.5秒の時点の `PROCESSLIST`: Bも**Cも** `Waiting for table metadata lock`。Aが確定した瞬間に、BとCが続けて終わった。**Cは、ただの1行の読み取りなのに、約3秒待たされた**
- 理由: Aの `SELECT` は、トランザクションが終わるまで、表の形を変えさせないロック（メタデータのロック）を持ち続ける。Bはそれを待つ。Bが「表の形を変える」順番待ちに並ぶと、その後に来たCは、Bを追い越せずに後ろに並ぶ（形を変える人を、いつまでも待たせないため）。`ALGORITHM=INSTANT` でも、最後の一瞬だけ、このロックが要る
- Bが待つ時間の上限 `lock_wait_timeout` の既定は **31,536,000秒（1年）**。Aが確定し忘れたまま（開きっぱなしの管理ツール、長いバッチ）だと、Bは待ち続け、その後の読み書きが全部止まる。本番のサービスが、列を1つ足しただけで止まる、よくある事故
- Bだけ `SET SESSION lock_wait_timeout = 1` にすると、Bは1秒で諦めて（`ERROR 1205: Lock wait timeout exceeded`）、Cはその直後に読めた。本番で `ALTER TABLE` をする時は、待つ時間を短くして、だめならやり直す。その前に、`PROCESSLIST` や `information_schema.INNODB_TRX` で、長く開いているトランザクションがないかを見る

### `ALTER TABLE` のやり方（`ALGORITHM`）

| やり方 | 中身 | 最中の書き込み |
|---|---|---|
| `INSTANT` | 表の情報だけを書き換える（列を最後に足す、など）。データは読まない | （一瞬で終わる。`docker compose exec` の時間を含めて0.28秒） |
| `INPLACE` | 表を作り直さずに、その場で変える（インデックスを足す、など）。`LOCK=NONE` を付けると、最中も読み書きできる | インデックスを足している最中の投稿が、**2 msで終わった** |
| `COPY` | 新しい形の表を作って、全部の行を写してから入れ替える（列の型を変える、など）。昔の `ALTER TABLE` はいつもこれだった | 最中の投稿は、`ALTER` が終わるまで**約0.5秒待たされた**（10万件。1億件なら何十分も止まる） |

- どのやり方になるかは、変更の種類で決まる。`ALGORITHM=INSTANT` などを書いておくと、そのやり方でできない変更なら、黙って `COPY` にせずにエラーで止まるので、本番で思わぬ長い停止を避けられる
- とても大きな表では、`COPY` の代わりに、写しの表を裏で作って少しずつ写し、最後に入れ替える道具（gh-ost・pt-online-schema-change）を使う（ステップ2の後の「MySQLを使うメリット」で挙げたもの）

### 問い

**問1. 削除キーを `SELECT` で確かめてから `DELETE` する時、同時に2人が同じ投稿を消すと、`FOR UPDATE` がないと何が起きるか**

- 待たされるのは `FOR UPDATE` が**ある**時。`FOR UPDATE` のない普通の `SELECT` は、誰も待たせず、誰にも待たされない（このステップのMVCC）。`public/step7/race_delete.php`（`SELECT` → 1秒かかる処理（削除キーの確認のつもり）→ 削除の記録を書く → `DELETE`）を、AとBが0.2秒ずらして同じ投稿に動かした

| | Aの結果 | Bの結果 | 削除の記録 |
|---|---|---|---|
| `FOR UPDATE` なし | 消した行1 →「削除しました」 | 「投稿はある」と読めた → 消した行**0** → **「削除しました」** | **2件**（AとB） |
| `FOR UPDATE` あり | 消した行1 →「削除しました」 | `SELECT … FOR UPDATE` で、Aが確定するまで**待たされ**、その後「投稿はない」と読んで →「その投稿はありません」 | 1件（A） |

- `FOR UPDATE` がないと、2人とも「ある」と読んで、2人とも成功と言われ、記録が2重になる。`DELETE` 自体は、同じ行を2回消しても2回目は何もしない（0行）ので、投稿の削除は壊れないが、**読んだ値を元に何かを決める処理**（記録を書く、残りの数から1を引く、ポイントを足す）は2重になる
- 直し方は2つ。(1) `FOR UPDATE` で読んで、確定するまで、ほかの人に同じ行を触らせない。(2) `DELETE` の結果の行の数（PDOの `rowCount()`・`exec()` の戻り値）を見て、0なら「もう消されていた」として、記録を書かずに取り消す
- ロックで待たされる時間は、ロックを取ってから確定するまでの長さで決まる。`FOR UPDATE` の後で重い処理（`password_verify`・外部へのリクエスト）をすると、その間ずっとほかの人を待たせる。重い確認は、できるだけロックを取る前に済ませる

**問2. 夜中の `ALTER TABLE` の時に、誰かがトランザクションを開いたまま帰っていたら、何が起きるか。事前に何を確かめるか**

- 待つ時間の上限は既定で1年なので、開いたままの人が閉じるまで、`ALTER TABLE` と、その後の読み書きが全部止まり続ける。朝になって、利用者が来た時に全部のリクエストが詰まる
- 事前に確かめること:
  - 長く開いているトランザクション: `SELECT * FROM information_schema.INNODB_TRX ORDER BY trx_started`（`trx_started` が古いもの）
  - 誰が表のメタデータのロックを持っているか: `performance_schema.metadata_locks`
  - `PROCESSLIST` で、`Sleep` のまま長くつながっている接続（トランザクションを開いたまま放置されたものは、`Sleep` に見える）
- やる時は、`SET SESSION lock_wait_timeout = 5` などで待つ時間を短くし、だめなら諦めてやり直す。どうしても進めるなら、開いたままの接続を `KILL`（その接続のトランザクションは取り消される）

**問3. デッドロックで取り消されたリクエストは、利用者からどう見えるか。アプリはどうするか**

- デッドロックで取り消された方は、**トランザクション全体が取り消される**ので、何も消えていない（このステップのデッドロックの実験で、Bは取り消され、Aだけが進んだ）。利用者には、PHPの `PDOException: SQLSTATE[40001] … Deadlock found` のエラー（何もしなければ、開発の設定ではエラーの画面、本番の設定では500）が見え、「消えていないのにエラー」になる
- ただし、**両方が失敗するのではなく、取り消されるのは片方だけ**で、もう片方は進んで成功する。そのため、取り消された利用者から見える結果は、2人が何を消そうとしていたかで変わる

| 2人が消そうとしていたもの | 進んだ方 | 取り消された方の画面 |
|---|---|---|
| 同じ投稿 | 消せた | エラーなのに、投稿は**消えている**（もう1人が消したため） |
| 別々の投稿 | 自分の投稿を消せた | エラーで、自分の投稿は残っている |

- ロックを取る順番をID順などにそろえると、互いに待つ形にならない。削除の結果と、削除できなかった理由を利用者に返す
- アプリでは、SQLSTATEが `40001`（MySQLのエラー番号1213）の時は、**トランザクションを最初から、数回までやり直す**（少し待ってから）。デッドロックは、同時に動いた時のめぐり合わせで起きるので、やり直すとたいてい通る。やり直しても同じ結果になるように（2回目で記録を2重に書かないように）作っておく

## ステップ8: 壊す・守る（2026-10-14）

当時のLAMPの掲示板の作り（削除キーは平文、SQLは文字列のつなぎ合わせ）を、実験用の表（`posts_old`・`admins`）と `public/step8/` のページで再現してから、実際の `bbs.php` に対策を入れた。実験用の表は終わったら消した。

### 8-1. SQLインジェクション

`step8/sqli.php` で、名前で探す `SELECT` と、IDと削除キーで消す `DELETE` を、3通りで書いた: つなぎ合わせ（`"... WHERE name = '$name'"`）・エスケープ（`real_escape_string`）・プリペアドステートメント。攻撃は、SQLの構造を変える値を送る。

| 攻撃 | つなぎ合わせ | エスケープ | プリペアド |
|---|---|---|---|
| `name` に `' UNION SELECT ... FROM admins -- ` | **管理者のパスワードが読めた** | 防げた（`'` の前に `\` が付く） | 防げた（値として扱う。0件） |
| `id`（数字、クォートで囲まない）に `0 OR 1=1 -- ` で削除 | **4件全部消えた** | **4件全部消えた** | 防げた |

- **UNION**: `UNION SELECT` で、別の表（`admins`）の列を、投稿の一覧に混ぜて返させる。列の数と型を合わせ、`information_schema` で表と列の名前を先に調べれば、アプリが触る予定のない表まで読める。`mysql.user`（DBのユーザーとパスワードのハッシュ）は、`bbs_app` に権限がないので読めなかった（ステップ2で権限を絞った効果）。`--` から行末はSQLのコメントで、後ろの `AND delete_key = ...` を無効にする
- **エスケープは「文字列の中の `'`」しか守らない**: `id` のような、クォートで囲まない数字の列に差し込むと、`'` が要らないので `real_escape_string` を通り抜ける。`OR 1=1` で全件が条件に合い、削除キーを知らずに全部消せた。**「エスケープしているから安全」は誤り**
- **プリペアドステートメントは、SQLの構造と値を分けて送る**: MySQLの一般ログ（`general_log`）で見ると、`Prepare`（`WHERE name = ?` のままのSQL）と `Execute`（値を当てはめる）の2段になっていた。SQLの形が先にDBに渡るので、値の中に何を書いても構造が変わらない。これが根本的な対策で、`bbs.php` は最初から全部プリペアド（PDOの `prepare`）で書いている
- **当時なぜ多かったか**: 2000年代のPHPの入門は `mysql_query("... '$_POST[x]' ...")` のつなぎ合わせが普通だった。`magic_quotes_gpc`（受け取った値に自動で `\` を付ける設定）が既定でオンだったので、エスケープの「ようなもの」が効いて見えたが、数字の列や、文字コードの食い違い（下）では破れた。`magic_quotes` はPHP 5.4（2012年）で廃止、`mysql_*` 関数はPHP 7（2015年）で削除された
- **エスケープは接続の文字コードに依存する**: `real_escape_string` は `set_charset` で決めた文字コードで動く。これを怠ると、GBKなどのマルチバイト文字で、`\` が別の文字の一部として食われてエスケープを破る古い攻撃がある。今回は `utf8mb4` を設定しているので、`\xbf\x27` は正しく `\xbf\x5c\x27` にエスケープされた

### 8-2. XSS

- **`h()`（`htmlspecialchars`）を1か所忘れるとどうなるか**は、day15・ステップ3で確かめたとおり。`bbs.php` は、本文・名前・日時・IDのすべてを `h()` に通している。テンプレートに直接書く形では、忘れやすさはday15の `print` と変わらない（エスケープしないのが既定で、毎回 `h()` を付けるのは人が覚えておく「お作法」）
- **`h()` を付けていても防げないXSS（`javascript:` のURL）**: `step8/xss_url.php` で、名前に付ける「ホームページURL」を `<a href="<?= h($url) ?>">` に入れた。`javascript:alert(document.cookie)` を `h()` に通しても、`href` にそのまま残り、クリックで動く。HTMLエスケープは `<`・`"`・`&` を文字参照に変えるだけで、スキーム名（`javascript:`）は変えないため。`http://` か `https://` で始まるかを確かめて弾いた。**エスケープは、値が入る場所（HTMLの本文・属性・URL・JavaScript）ごとに必要なものが違う**（ステップ3の寄り道と同じ）
- **CSP（最後の守り）**: `step8/csp.php` で、エスケープを1か所わざと外し、`Content-Security-Policy: default-src 'self'; script-src 'self'`（インラインのスクリプトを許さない）を付けた。ヘッダーが送られることは確認した。スクリプトを止めるのはブラウザで、CSPがあれば `onerror="..."` のようなインラインのハンドラは動かず、コンソールにCSP違反が出る（組み込みブラウザは自分で立てた `localhost` を開けないので、ブラウザでの実行の可否はここでは動かしていない）。エスケープが本来の守りで、CSPは「1か所忘れた時に被害を抑える」2枚目の守り

### 8-3. CSRF

day15では状態を持てず、Originヘッダーで断った。今回はセッション（`$_SESSION`。ステップ5）にトークンを1つ持ち、フォームに埋めて突き合わせる。

- `bbs.php` の先頭で `session_start()` し、`$_SESSION['csrf']` がなければ `random_bytes(32)` で作る。両方のフォームに `<input type="hidden" name="csrf">` で埋める
- POSTの最初で、フォームのトークンとセッションのトークンを `hash_equals` で比べ、違えば403。**別のサイトのページからは、このセッションのトークンを読めない**（別オリジンのCookieもJavaScriptも届かない）ので、正しい値を送れない
- 確かめた: トークンなしのPOSTは403、正しいトークンのPOSTは303で投稿できた。トークンは使い捨てではないので、同じトークンで100件同時投稿してもすべて303で、IDは重ならなかった（ステップ4と同じ）
- `hash_equals` を使うのは、一致した文字数で比べる時間が変わらないため（day5の署名の実験と同じ）。`===` だと、合っている文字数を手がかりに1文字ずつ当てられる恐れがある
- Cookieの属性（`HttpOnly`・`SameSite`。ステップ5で見た）も、CSRFの守りになる。`SameSite=Lax`（今のPHPの既定）だと、別サイトからのPOSTにはCookieが付かないので、セッション自体が成立しない。トークンは、それでも通る経路（古いブラウザなど）への2枚目の守り

### 8-4. 削除キー（`password_hash` / `password_verify`）

- `bbs.php` は、投稿の時に `password_hash($key, PASSWORD_DEFAULT)` でハッシュにして保存し、削除の時に `password_verify` で突き合わせる。削除は、IDで投稿を引き、ハッシュと照合してから `DELETE`（ステップ2で `bbs_app` に `DELETE` の権限を渡した。day13で見たRLSのような行ごとの権限はMySQLにないので、持ち主の確認はアプリで行う）
- `PASSWORD_DEFAULT` は今は **bcrypt**（`$2y$10$...`、60文字。コスト・ソルト・ハッシュが1つの文字列に入る）。**同じキーでも毎回ハッシュが違う**（ソルトが乱数）。day15では、DESの `crypt`（8文字で切り捨て、`password` と `password99` が同じハッシュになる）を避けて、SHA-512の `crypt` を自分で選んだ。言語の標準に正しいやり方（ソルト・引き延ばし・将来のアルゴリズムの変更を含む）が入っているので、自分で選ばなくてよくなった
- **「投稿がない」と「削除キーが違う」を言い分けない**: 存在しないNo.も、間違ったキーも、同じ403（記事No.か削除キーが違います）。存在を外から探られないように（day13の「存在しないと権限がないは区別できない」と同じ）
- 削除キーが空の投稿は、ハッシュも空文字で、`password_verify(..., '')` が必ず false になるので消せない（day15の「キーなし = 消せない投稿」と同じ）

### 8-5. エラーの見せ方（開発 / 本番）

DBを止めて `bbs.php` を開き、`php.ini` の開発用・本番用で比べた。

| | 開発用（`php.ini-development`） | 本番用（`php.ini-production`） |
|---|---|---|
| 状態コード | 200 | 500 |
| 画面 | `Fatal error: Uncaught PDOException ...` と、呼び出しの履歴・ホスト名・ユーザー名・ファイルのパス（ステップ3） | 空 |
| 原因 | 画面に出る | `log_errors` で、サーバーの中のログ（本番用の既定では stderr → Apacheのログ → `docker compose logs`）にだけ出る |

- 開発用のまま公開すると、DBのエラー1つで、接続先・ユーザー名・ディレクトリの構成が見に来た人に見える（SQLインジェクションの下調べに使われる）。本番は `display_errors = Off` で、画面は500だけにし、原因はログに残す
- `bbs.php` のDockerfileは開発用を使っている（ステップ1）。本番に出すなら、イメージを本番用に切り替える（今回は切り替えて確かめ、開発用に戻した）

### まとめ: day15との対応

| 脅威 | day15（CGI・ファイル） | day16（LAMP・DB） |
|---|---|---|
| SQLインジェクション | 起きない（ファイルなのでSQLがない） | プリペアドステートメント（構造と値を分ける）。エスケープでは数字の列を守れない |
| XSS | `escape_html`。1か所忘れると起きる | `htmlspecialchars`。同じく忘れると起きる。`javascript:` のURLはエスケープでは防げず、CSPが2枚目の守り |
| CSRF | 状態を持てず、Originヘッダーで断った | セッションにトークンを持てる。`SameSite` Cookieと合わせて2枚 |
| 削除キー | DESを避けてSHA-512の `crypt` を自分で選んだ | `password_hash`（bcrypt）が標準で入っている |
| エラーの情報漏れ | ヘッダーを書き忘れると500（情報は漏れない） | 開発用の設定のまま公開すると、接続先やパスが画面に出る |

DBとフレームワーク（PHPの標準関数）があることで、SQLインジェクションという新しい脅威が増えた一方、CSRF対策（セッション）と削除キーのハッシュ（`password_hash`）は、自分で仕組みを用意しなくてよくなった。

## ステップ9: ファイルのアップロード（2026-10-15）

掲示板本体には組み込まず、`public/step9/`（危ない版・安全版）と、書き込めるアップロード先（`public/uploads/`）で、仕組みと事故を確かめた。`public` は読み取り専用でマウントしているので、`uploads/` だけは書き込める別のマウントにした（`compose.yaml`）。最初は名前付きボリュームにしたが、リポジトリの `uploads/.htaccess` がコンテナから見えないので、`./public/uploads` をそのまま（`:ro` なしで）マウントする形にした。

### Webシェル: 画像のふりをした `.php` でサーバーのコードが動く

`step9/upload_vuln.php`（当時よくあった危ない版）は、**送られてきた `Content-Type`（`$_FILES['type']`）だけで画像かを判定し、元のファイル名のまま保存する**。この値はブラウザ（攻撃者）が決めるので、PHPのコードを書いた `cat.php` を `type=image/png` と偽って上げると通る。

```
$ curl -F 'image=@evil.php;filename=cat.php;type=image/png' .../upload_vuln.php
保存した: /uploads/cat.php
$ curl '.../uploads/cat.php?c=id'
webshell active: uid=33(www-data) gid=33(www-data) ...
$ curl '.../uploads/cat.php?c=cat /etc/passwd'
webshell active: root:x:0:0:root:/root:/bin/bash ...
```

上げた `cat.php` を開くと、サーバーで任意のコマンドが動いた（`id`・`/etc/passwd` の中身）。**理由はステップ1の設定**: `docker-php.conf` の `<FilesMatch \.php$> SetHandler application/x-httpd-php` は、ドキュメントルートの下なら**どこの `.php` でも実行する**。アップロード先がその下にあり、`.php` を置けると、そのまま実行される。day15のXSS（投稿者のブラウザでスクリプトが動く）より深刻で、**サーバー自身でコードが動く**（day16のもう1つの代表的な事故）。

### 守りを3枚重ねる（`step9/upload_safe.php`）

| 守り | 内容 | 外すと |
|---|---|---|
| 1. 中身で判定する | `finfo` で先頭のバイト（マジックナンバー）を見て、画像の種類と拡張子を決める。`$_FILES['type']` もファイル名も使わない | `cat.php`（finfoでは `text/x-php`）が通る |
| 2. ファイル名を付け直す | `bin2hex(random_bytes(8)) . '.png'`。元の名前（`cat.php`・`../` を含みうる）は捨てる | 元の名前・拡張子で保存され、`.php` や、`../` で別の場所に置かれる |
| 3. 置き場所でPHPを動かさない | `uploads/.htaccess` で `.php` などへのアクセスを断つ | 1・2をすり抜けた `.php` が実行される |

- 確かめた: 安全版に `cat.php`（`type=image/png` と偽装）を上げると「画像ではありません（中身は text/x-php）」で弾き、本物のPNGは中身で `image/png` と判定して、サーバーが付けた名前で保存し、`200 image/png` で画像として開けた
- **3枚目は「先に上げてしまった後」の最後の守り**: 1・2を入れる前に上げた `cat.php` を、`.htaccess` を置いた後に開くと **403** になり、実行されなくなった
- **`.htaccess` の書き方でつまずいた**: 最初に `php_admin_flag engine off`（PHPを止める一番強い指示）を書いたら、`.htaccess` では使えず（`php_admin_flag not allowed here`）**500**になった。`php_admin_*` はサーバーの設定にしか書けない。`<FilesMatch "\.(php[0-9]?|phtml|phar)$"> Require all denied` で、`.php`・`.phtml`・`.phar` へのアクセスそのものを断った
- **`move_uploaded_file` を使う**: 普通の `rename` ではなく、これを使う。`move_uploaded_file` は、その一時ファイルが本当に今のリクエストでアップロードされたものかを確かめてから動かす（`is_uploaded_file` 相当）。`rename` だと、`tmp_name` にサーバーのパスを細工された時に、別のファイルを動かしうる
- 本番では、置き場所をドキュメントルートの外にする（Webから直接開けない所に置き、画像を返す時はPHPを通す）方がより確実。今回は「ドキュメントルートの下に置いて、PHPを止める」形で確かめた

### 大きい・多いファイルは、どの設定で止まるか

| 送ったもの | 結果 |
|---|---|
| 3 MB（`upload_max_filesize = 2M` 超え） | `$_FILES['image']['error']` が **1**（`UPLOAD_ERR_INI_SIZE`）。リクエスト自体は届く |
| ファイル21個（`max_file_uploads = 20` 超え） | 20個目まで（実測6個分しか `$_FILES` に入らず）、`Maximum number of allowable file uploads has been exceeded` の警告。`$_POST` も空になった |
| 9 MB（`post_max_size = 8M` 超え） | `$_FILES` も `$_POST` も**空**（ステップ1の問2と同じ。本文全体が大きすぎると、PHPは分けるのをやめる） |

- 大きさの制限は3段（1ファイル `upload_max_filesize` < 本文全体 `post_max_size`、個数 `max_file_uploads`）。どれを超えたかで、`error` の番号・警告・`$_FILES` が空、と出方が違う。アプリは `error` の番号を見て、利用者に理由を返す
- Apacheにも `LimitRequestBody`（既定1 GB）があり、これを超えるとPHPに渡る前に413になる（ステップ1）

### 問いと答え合わせ

**問1. 本物のPNGの先頭に、後ろにPHPを足したファイル（ポリグロット）を上げたら、どの守りが効くか**

- 正解。`finfo` は**先頭のバイトだけ**を見るので、このファイルを `image/png` と認めて通した（1枚目はすり抜ける）。それでも、**2枚目（名前を付け直す）が効いた**: サーバーが `.png` の名前を付けるので、開いても `SetHandler \.php$` に当たらず、PHPとして実行されず、ソースが文字として見えるだけだった（`200 image/png`）
- もし名前を付け直さず、元の `cat.php` のまま保存していたら、中身が正しいPNGでも `.php` なので実行された。**「中身が画像か」だけでは足りず、「どの名前で保存するか」「その場所でPHPが動くか」まで揃えて初めて安全**。守りを3枚重ねる理由がこれ

**問2. 攻撃者が自分で `.htaccess` も上げられたら、何が起きるか**

- `.htaccess` は、**Apacheの設定を、ディレクトリごとに、そのディレクトリに置いたファイルで上書きする仕組み**（ステップ1・11）。管理者でなくても、自分のフォルダに置くだけで、そのフォルダの動きを変えられる。ステップ9で、アップロード先に `<FilesMatch> Require all denied` を置いて「ここでは `.php` を動かさない」と設定したのが、まさにこれ
- 「外部からそこのフォルダにアクセスできるようになる？」→ アクセスできること自体は変わらない（`uploads/` はもともとWebから開ける）。変わるのは**そのフォルダでのApacheの振る舞い**。攻撃者が、PHPを動かす設定を書いた `.htaccess` を上げて、こちらの `.htaccess` を上書きできると、止めたはずのPHPが復活する
- 確かめた: 攻撃者の `.htaccess`（`AddHandler application/x-httpd-php .png` で、`.png` までPHPとして動かす設定）を
  - **危ない版**（`Content-Type` を信じる）: `filename=.htaccess` で上書きできてしまった。ステップ1で `AllowOverride All` にしているので、この設定が効き、PHPが復活する
  - **安全版**: `finfo` が `.htaccess` を `text/plain` と見て弾いた。さらに、名前を付け直すので `.htaccess` という名前では保存できない
- 防ぐには、ステップ9の3枚（中身で判定・名前を付け直す）がそのまま効く。加えて、置き場所を `AllowOverride None` にすれば、`.htaccess` を置かれても読まれない。一番確実なのは問3（ドキュメントルートの外に置く）

**問3. 置き場所をドキュメントルートの外にしたら、画像をどう表示するか**

- 正解。**画像を返す専用のPHP**を1つ作り、そのURL経由で表示する（`<img src="/image.php?id=123">`）。そのPHPが、ドキュメントルートの外のファイルを読んで、`Content-Type: image/png` を付けて `readfile` で返す
- 利点: アップロード先がWebから直接開けないので、`.php` を置かれても `.htaccess` を置かれても、URLで開かれようがない（Apacheがそのフォルダを配らない）。返すPHPの中で、ログインの確認（この画像を見てよい人か）や、IDからファイル名を引く（連番で他人の画像を見られないように）もできる
- 代償: すべての画像が1回PHPを通るので、静的ファイルをそのまま返すより遅い（ステップ10の速さにつながる）。アクセスの多いサイトでは、CDNや `X-Sendfile`（PHPはヘッダーだけ返し、ファイルの送信はApacheに任せる）を使う

## ステップ10: 速さ（2026-10-15）

day15のCGI（8080）を起動し直して並べ、`ab`（ApacheBench）で測った。`ab` は `localhost` をIPv6で引いて `apr_socket_connect(): Invalid argument` で失敗するので、`127.0.0.1` で叩く（Dockerは `127.0.0.1` にバインドしている）。測る前に、OPcacheにコンパイル結果を、バッファプールにデータを載せるウォームアップをしてから測った。

### 1リクエストの速さ（`ab -n 2000 -c 10`）

| 対象 | req/s | ms/req | |
|---|---|---|---|
| 静的ファイル（Apacheがそのまま返す） | 2,772 | 3.6 | |
| 最小のPHP（mod_php、DBなし） | 4,369 | 2.3 | |
| **掲示板（mod_php + MySQL、20件）** | **2,250** | **4.4** | |
| day15 CGI（掲示板） | 335 | 29.9 | day15の記録（30.5 ms）とほぼ同じ |
| （参考）day14 Go + PostgreSQL | — | 2.1 | day15の記録。8080がday15と競合するので再測定せず |

- **mod_phpの掲示板（4.4 ms）は、CGIの掲示板（29.9 ms）の約7倍速い**。day15で見た、CGIが毎回やり直していた「プロセスの起動 + モジュールの読み込み（約11 ms）+ 解釈」が、mod_phpでは消える（プロセスは常駐、OPcacheがコンパイル結果を使い回す。ステップ1・5）
- day14のGo（2.1 ms）には届かない（約2倍遅い）。GoはDBの接続プールを持ち続け、1つのプロセスの中で処理する。mod_phpは、リクエストごとに変数を作り直し、DBにつなぎ直す（ステップ5）。その代わり、CGIほど遅くはない、中間の位置
- 最小のPHP（2.3 ms）が静的ファイル（3.6 ms）より速かったのは意外。静的ファイルは、Apacheがファイルを開き、更新日時やETagなどの条件付きリクエスト用のヘッダーを組み立てて返すのに対し、`hello.php` は短い文字列を出すだけだった。どちらも軽く、差は小さい

### OPcacheのオン・オフ

`conf.d` に `opcache.enable=0` を置いて `apachectl graceful` し、比べた。

| | OPcache オン | オフ |
|---|---|---|
| 最小のPHP | 4,090 req/s（2.4 ms） | 2,972 req/s（3.4 ms） |
| 掲示板 | 2,314 req/s（4.3 ms） | 1,458 req/s（6.9 ms） |

- OPcacheは、**PHPのファイルを実行できる形に変換（コンパイル）した結果を、メモリに取っておいて使い回す**（ステップ1）。オフだと、リクエストのたびに `.php` を読み直して変換し直す
- 掲示板で約1.6倍の差。掲示板は `bbs.php` に加えて `require` した `db.php` も変換するので、最小のPHP（約1.4倍）より効く
- CGIは、OPcacheのオフよりさらに遅い。OPcacheオフでも「プロセスは常駐」しているが、CGIは「プロセスの起動」からやり直すため。速さの差は、コンパイルの使い回し（OPcache）と、プロセスの常駐（mod_php）の2つから来ている

### バッファプール（InnoDBがデータをメモリに載せる所）

`innodb_buffer_pool_size` は128 MB。掲示板の表（10万件）は約14.5 MB（ステップ6）なので、全部載る。MySQLを再起動して、10万件の `body` を全部読むクエリを繰り返した。

| | ディスクからの読み（`Innodb_buffer_pool_reads`） |
|---|---|
| 再起動の直後（冷えている） | 1,030 |
| 1回目の全件読みの後 | 1,128（+98。ディスクから読んだ） |
| さらに3回読んだ後 | 1,128（増えない。全部メモリで済んだ） |

- 1回目はディスクから読み（冷えている）、2回目からはメモリで済む（温まった）。論理読みのうちメモリで済んだ割合（ヒット率）は95.85%
- 壁時計の時間では、冷・温の差は見えなかった（0.11〜0.15秒）。表が小さくて全部メモリに載るうえ、`docker compose exec` の往復（約0.1秒）が時間の大半を占めるため。**この大きさでは、バッファプールの冷・温より、往復の方が大きい**。本番の、メモリに載り切らない大きな表では、冷えている時のディスクの読みが効いてくる（再起動の直後に遅い、という形で出る）

### preforkのプロセスとメモリ（同時50で負荷）

- 子プロセスは、負荷なしで5〜6、同時50の負荷の最中で9まで増えていた（`ab` がすぐ終わるので、倍々でゆっくり増える途中までしか見えない。ステップ1の問1）
- 子1つの見かけのメモリ（RSS）は約20 MBだが、**自分だけが持っているのは約0.7 MB**で、残りは親と共有（ステップ5のコピーオンライト）。人数で割った `Pss` は約3 MB
- 子の数の上限は `MaxRequestWorkers = 150`。同時150リクエストまでで、それを超えると待たされる（ステップ1）。**持続的なDBの接続を使うと、子150に対してMySQLの接続も150になり、`max_connections = 151` にすぐ届く**（ステップ5）。mod_php + preforkで同時接続を増やすには、子を増やす → メモリとDBの接続が要る、という形で頭打ちになる。これが、次のLEMP（nginx + PHP-FPM。処理のプロセスと接続を分けて持つ）につながる

## ステップ11: レンタルサーバーの世界（2026-10-15）

2000年代のLAMPが広まった仕組み（`.htaccess`・mod_rewrite・phpMyAdmin・バックアップ）を確かめた。

### `.htaccess`: ディレクトリに置くだけで設定を上書きする

- `.htaccess` は、Apacheの設定を、**そのディレクトリに置いたファイルで上書きする仕組み**。管理者でなくても、自分のフォルダに置くだけで動きを変えられる（ステップ9の `uploads/.htaccess`、ステップ1の `tenant/.htaccess` で見た）。レンタルサーバーで、借りた人が設定を変えられる入口
- 効くかどうかは `AllowOverride` で決まる。`apache2.conf` は `<Directory /var/www/> AllowOverride None` だが、ステップ1で入った `docker-php.conf` が `AllowOverride All` で上書きしている（後の設定が勝つ）
- **`AllowOverride All` は遅い**: `.htaccess` を効かせると、Apacheは**リクエストのたびに、目的のファイルに至るすべての親ディレクトリの `.htaccess` を探して読む**（ディスクにあるかを確かめる）。`hello.php` で比べると、`All` で3,380 req/s、`None`（`.htaccess` を一切読まない）で4,838 req/s。約1.4倍の差
- 代わりに `None` にすると、rewrite も、ステップ9の `uploads/.htaccess` の守り（`.php` を断つ）も効かなくなる。速さと、借りた人の自由・安全のトレードオフ。本番で設定を自分で変えられるなら、`.htaccess` を使わず、サーバーの設定（`<Directory>`）に直接書く方が速い

### mod_rewrite: きれいなURL

`a2enmod rewrite` で有効にし、`public/.htaccess` に書いた。

```apache
RewriteEngine On
RewriteCond %{REQUEST_FILENAME} !-f     # 実在するファイルは
RewriteCond %{REQUEST_FILENAME} !-d     # 実在するディレクトリは、書き換えない
RewriteRule ^posts/([0-9]+)$ bbs.php?before=$1 [L,QSA]
```

- `/posts/50000` を開くと、内部で `bbs.php?before=50000` になった（URLは `/posts/50000` のまま、`No.50000`・`No.49999`… が返る）。`index.php` を見せずにきれいなURLにする、当時のブログ（WordPressのパーマリンク）の定番
- **`RewriteCond` で実在のファイルを除く**のが肝。これがないと、`static.html` や画像のリクエストまで `bbs.php` に飛ぶ。`!-f`（ファイルがない）`!-d`（ディレクトリがない）時だけ書き換える。確かめると、`/static.html` はそのまま200で返った
- mod_rewrite は Dockerfile に `a2enmod rewrite` を足して残した（実験では手で有効にしただけ）

### phpMyAdmin

`compose.yaml` に `phpmyadmin:5` を足した（`--profile tools` の時だけ起動、`http://localhost:8082`、`root`/`root-pass`）。ブラウザからテーブル・行・SQLを見られる、レンタルサーバーの定番の道具。コマンドの `mysql` でやってきたことを画面でやる。記録として compose に残し、コンテナは止めた。

### バックアップ（`mysqldump`）と、時点を指定した復旧（PITR）

`mysqldump` のバックアップだけでは、「バックアップの後、事故の前」の変更が戻せない。バイナリログ（すべての変更の記録）と組み合わせて、事故の**直前**まで戻す（PITR = Point-In-Time Recovery）。バイナリログは既定で有効（`log_bin=1`、`ROW` 形式）。

筋書き: バックアップ（10万件）→ 大事な投稿を1件足す（10万8件）→ **`WHERE` を忘れた `DELETE FROM posts` で全部消す（0件）**。

```bash
# 1. バックアップ（--source-data=2 で、この時点のバイナリログの位置も記録）
mysqldump -uroot -p --source-data=2 --databases bbs > backup.sql   # 14 MB、位置 binlog.000007:198

# 2. 事故の後、バックアップを戻す（この時点 = 10万件。大事な投稿も事故も含まない）
grep -v GTID_PURGED backup.sql | mysql -uroot -p          # 同じサーバーに戻すので GTID_PURGED の行は外す

# 3. バイナリログを、バックアップの位置から「事故の直前」まで再生する
mysqlbinlog --skip-gtids --start-position=198 --stop-position=558 binlog.000007 | mysql -uroot -p bbs
```

- **結果: 10万8件に復旧**。バックアップ後の大事な投稿（No.131301）も戻り、事故の全件削除は含まれていない
- **止める位置の見つけ方**: バイナリログのイベントを位置つきで見ると、大事な投稿は `Write_rows`（425）→ `Xid`（コミット。558で終わる）、その後に事故の `DELETE` が `Query`（BEGIN、638）→ `Delete_rows`（778〜）と続いていた。コミットの終わり（558）で止めれば、投稿は入り、削除は入らない。`ROW` 形式なので、`DELETE FROM posts` は、消した10万行が1行ずつ `Delete_rows` に記録されていた（バイナリログが12 MB）
- **つまずき**:
  - 同じサーバーに戻すと、バックアップの `SET @@GLOBAL.GTID_PURGED` が既存のGTIDと衝突して `GTID_PURGED cannot be changed` で失敗した。その行を外して戻した（本来は、新しいサーバーに戻すのが筋）。再生も `--skip-gtids` で、GTIDの重複チェックを外した
  - `mysqlbinlog` は、`mysql:9.7` イメージの `PATH` になく（`command not found`）、`/usr/libexec/mysqlsh/mysqlbinlog` にあった
  - バイナリログの時刻はサーバーのタイムゾーン（UTC）で、`--stop-datetime` に手元（JST）の時刻を渡すと9時間ずれる。位置（`--stop-position`）で止める方が確実だった
- バックアップだけでは、最後のバックアップ以降の変更が丸ごと失われる。PITRは、バックアップ（土台）＋ バイナリログ（そこからの変更）で、任意の時点に戻せる。day11のバッチの「冪等・やり直し」とは別の、「消してしまったものを戻す」側の備え

## ステップ12: Linuxに積み上げる（2026-10-15）

Composeでは web（`php:apache`）と db（`mysql`）を別のコンテナにした。ここでは、day9・day11と同じ systemd 入りUbuntu（EC2/GCEの代わり）に、`apt` でApache・MariaDB・PHPを**1台に積み上げて**、昔ながらの「レンタルサーバー1台」の形と比べた（`linux/Dockerfile`）。

```bash
docker build -t day16-linux linux/
docker run -d --name day16-linux --privileged --cgroupns=host -v /sys/fs/cgroup:/sys/fs/cgroup:rw day16-linux
```

### 1つの `apt install` で、依存ごと入る

```
apt-get install apache2 mariadb-server php libapache2-mod-php php-mysql
```

- Apache 2.4.66・MariaDB 11.8・PHP 8.5 が、依存（PHPのモジュール、MariaDBのクライアントなど）ごとまとめて入った
- **MySQLではなくMariaDB**: Ubuntuの `apt` の既定は MariaDB（MySQLの分家。ステップ2の「MySQLはOracleのものになり、それを嫌った人がMariaDBを作った」）。使い方はほぼ同じで、`mysql` コマンドは `mariadb` へのリンク
- **ApacheでPHPを動かすのは `libapache2-mod-php`**: これが mod_php（ステップ1）。入れた時点で `mods-enabled/php8.5.load` が自動で有効になった

### 1台に同居し、systemd が両方を管理する

- `systemctl is-active apache2 mariadb` が両方 `active`。Composeでは別のコンテナ（別のプロセス空間）だったものが、1台のLinuxの中で、2つのサービスとして動く
- サービスの起動・停止・自動起動は systemd（day9・day11）。Composeでは、コンテナの起動と `depends_on`・healthcheck が担っていた役割

### Ubuntuの設定ファイルの分け方

ステップ1の `php:8.5-apache`（Debianベース）と、置き場所や仕組みが少し違う。

| | 中身 |
|---|---|
| `mods-available/` ↔ `mods-enabled/` | 使える設定と、有効な設定。`mods-enabled/php8.5.load` は `mods-available/` への**シンボリックリンク**で、`a2enmod`（リンクを作る）・`a2dismod`（消す）で切り替える |
| `sites-available/` ↔ `sites-enabled/` | サイトの設定（`VirtualHost`）。既定は `000-default.conf`。`a2ensite`・`a2dissite` で切り替える。IISの「サイト」に当たる |
| `conf-available/` ↔ `conf-enabled/` | その他の設定。`a2enconf`・`a2disconf` |
| `/etc/php/8.5/apache2/php.ini` と `/etc/php/8.5/cli/php.ini` | **PHPの設定が、Apache用とコマンドライン用で別**。ステップ1の公式イメージは1つだったが、Ubuntuは、同じPHPでも動かし方（SAPI。ステップ1）ごとに `php.ini` を分ける |

`a2enmod`・`a2ensite` は、`available` のファイルへのシンボリックリンクを `enabled` に作る・消すだけの仕組み。「設定の本体」と「有効にするかどうか」を分けている。

### 1台で掲示板が通る

MariaDBに掲示板のDB・ユーザー（`bbs_app`）・テーブルを作り（Composeの `db/init` と同じ内容）、`/var/www/html` にPHPを置いて、`localhost` のMariaDBにつないだ。ブラウザ（127.0.0.1）→ Apache → PHP → MariaDB で、投稿が返った。Composeとの違いは、**DBのホスト名が `db`（サービス名）ではなく `localhost`** になること（1台の中なので）。

### まとめて動く・まとめて上がる

- **1つのイメージ558 MB**（Ubuntu + Apache + MariaDB + PHP）。Composeは web 535 MB + db（`mysql:9.7`）954 MB の2つ。1台は、全部入って1つで済むが、Webだけ・DBだけを別のマシンに分ける・片方だけ増やす、ができない
- **`apt upgrade` で、Apache・MariaDB・PHPがまとめて上がる**。1コマンドで全部新しくできる反面、「PHPだけ古いバージョンに留める」はやりにくい。Composeは、イメージのタグを**サービスごとに個別に**上げる（`php:8.5` → `8.6`、`mysql:9.7` は据え置き、のように分けられる。day7のDependabotも、イメージごとにPRを出した）
- **`mariadb-secure-installation`**（`mysql_secure_installation` の MariaDB版）: rootのパスワード設定・匿名ユーザーの削除・テスト用DBの削除などを対話で行う。公式イメージは、これに当たる初期化を環境変数（`MYSQL_ROOT_PASSWORD`）で自動化している

### 1台 vs Compose（層を分ける）

| | 1台に積み上げる（apt） | Compose（層ごとに別コンテナ） |
|---|---|---|
| 入れ方 | `apt install` 1回で依存ごと | サービスごとにイメージを選ぶ |
| サービスの管理 | systemd（`systemctl`） | Composeとコンテナの `depends_on`・healthcheck |
| DBのホスト名 | `localhost`（同じ台の中） | `db`（サービス名で名前解決。day6） |
| 更新 | `apt upgrade` でまとめて | イメージのタグをサービスごとに |
| 分ける | できない（1台に全部） | Webだけ・DBだけを別のマシン・別のスケールに（day5・day6） |
| 今の主流 | レンタルサーバー、小さな構成 | コンテナ、クラウド |

レンタルサーバーやVPSの「1台に全部」は、`apt` で積み上げる形。day5〜day6で見たコンテナ・クラウドは、層を分けて、別々に動かし・増やす形。同じLAMPでも、どこで動かすかで組み立て方が変わる。

## ステップ13: まとめ（2026-10-15）

### day15（CGI）→ day16（LAMP）で、何が変わったか

day15と同じ掲示板（投稿フォーム・新しい順の一覧・削除キー）を、LAMPで作り直した。

| | day15（CGI + Perl + ファイル） | day16（LAMP: Apache + mod_php + MySQL） |
|---|---|---|
| プロセス | リクエストごとに起動（30.5 ms） | 常駐した子を使い回す（4.4 ms。約7倍速い） |
| リクエストの読み取り | 自分で書く（`parse_form`・`%XX` を戻す） | `$_GET`・`$_POST` に入っている |
| 保存 | テキストファイル（`flock`・IDの計算・`rename`） | MySQL（`AUTO_INCREMENT`・InnoDBのロック・`DELETE`） |
| エスケープ | `escape_html`（自作） | `htmlspecialchars` |
| 削除キー | DESを避けてSHA-512の `crypt` を自分で選ぶ | `password_hash`（bcrypt）が標準 |
| CSRF | 状態を持てず、Originで断る | セッションにトークンを持てる |
| 状態コード | `Status:` を文字列で書く | `http_response_code()` |

### LAMPで楽になったもの・新しく増えた危うさ

| | 楽になった | 新しく増えた危うさ |
|---|---|---|
| 保存 | ロック・ID・削除を、DBが引き受ける | **SQLインジェクション**（文字列結合。ファイルにはなかった脅威） |
| 文字コード | `utf8mb4` で日本語・絵文字 | 接続・テーブル・サーバーで食い違うと黙って化ける。照合順序で「ハハ＝パパ」 |
| 状態 | セッションでCSRF対策・ログイン | 置き場所（2台で共有できない）・Cookieの属性・固定化 |
| エラー | スタックトレースで原因が分かる | 開発の設定のまま公開すると、接続先やパスが画面に漏れる |
| アップロード | 画像を付けられる | **Webシェル**（`.php` を置かれてサーバーでコードが動く） |
| 運用 | `.htaccess`・phpMyAdmin・レンタルサーバー | `.htaccess` を誰でも書ける危うさ・`AllowOverride All` の遅さ |

day15の脅威（XSS・CSRF・ファイルの同時書き込み）は、LAMPでも形を変えて残る（XSSは `h()` の付け忘れ、CSRFはトークンの置き場所）。その上に、DBとファイルのアップロードという新しい道具の分、SQLインジェクションとWebシェルが足された。**道具が増えると、できることも、間違え方も増える**。

### day14（仕様が先のGo）とも並べる

| | day14: Go + PostgreSQL（仕様が先） | day16: LAMP（mod_php + MySQL） |
|---|---|---|
| プロセス | 1つの常駐プロセス、ゴルーチン | preforkの子を使い回す |
| 速さ | 2.1 ms | 4.4 ms |
| リクエストごと | ハンドラーを呼ぶだけ（変数は共有、データ競合に注意） | 変数を作り直す（share-nothing、競合はない） |
| 状態 | メモリに持ち続ける | セッション・APCuなど、置き場所を選ぶ |
| 入力の検証 | OpenAPIの仕様 + コード | `h()`・プリペアド・CHECK制約を、手で各所に |
| デプロイ | バイナリ1つ（scratch 10 MB） | ファイルを置く（ビルドなし） |

Goは「起動時に作って共有し続ける・速い・競合に注意」、mod_phpは「毎回作り直す・中間の速さ・競合はないが毎回の手間」。CGIは「毎回全部やり直す・遅いが単純」。**どこまでを常駐させ、どこまでを毎回作り直すか**の選び方が、速さと作りやすさを決めている（ステップ5・10）。

### 今もLAMPが残っている理由

- **ファイルを置けば動く**。ビルドもデプロイの仕組みも要らない。レンタルサーバーに`apt`で積み上げるか、最初から入っている
- **WordPress**がLAMPの上で動き、今もWebの大きな割合を占める（アイデアメモの「ブログ・メディア運営」）
- **mod_php + preforkは、CGIほど遅くない**。小〜中規模のサイトには十分。同時接続を増やすと、子の数とDBの接続で頭打ちになる（ステップ10）→ それを分けて持つのが、次のLEMP（nginx + PHP-FPM）
- share-nothing（毎回作り直す）なので、**1つのリクエストの失敗が、次のリクエストに残らない**。データ競合を考えなくてよく、素人でも壊しにくい

### 次（Webスタックの変遷の3つ目）

次はLEMP（nginx + PHP-FPM）。mod_php + preforkの「処理のプロセスと同時接続が結びついている」頭打ち（ステップ10）を、PHP-FPM（処理のプロセスを別に持つ。IISのアプリプールに当たる。ステップ11の寄り道）で分ける。day3・day6のnginxとつながる。

## 確かめたいこと（着手前に書いたもの）

| 確かめたいこと | 結果 |
|---|---|
| `mod_php` はCGIと比べて、どこが速くなるのか | 3つとも消える。プロセスは常駐（起動しない）、モジュールは読み込んだまま、OPcacheがコンパイル結果を使い回す。掲示板で4.4 ms（CGI 29.9 msの約7倍。Go 2.1 msには届かず中間）。OPcacheを切ると6.9 ms（ステップ10） |
| DBに任せると、day15で自分で書いたものはどのくらい消えるか | ほぼ全部。IDは `AUTO_INCREMENT`、同時の書き込みはInnoDBのロック（100件同時でもIDが重ならない）、削除は `DELETE` 1文。day15の `flock`・IDの計算・`rename` での書き直しが、どれも要らなくなった（ステップ4・7） |
| SQLインジェクションはなぜ多かったか。プリペアドは何を分けているか | 当時の入門が `mysql_query("... '$_POST[x]' ...")` の文字列結合で、`magic_quotes` が効いて見えたため。プリペアドは、SQLの構造（`WHERE name = ?`）と値を別々にDBへ送る（一般ログで `Prepare` と `Execute` の2段を確認）。エスケープは数字の列を守れない（ステップ8） |
| セッションで状態を持てると、何が解決し何が要るか | CSRFトークンを持てる（day15はOriginで断るしかなかった）。代わりに、置き場所（`/tmp` のファイル。2台にすると共有できない。ステップ5）、Cookieの属性（`HttpOnly`・`SameSite`）、リクエストの間ロックされること（ステップ5）が要る |
| HTMLにコードを埋め込む書き方は、楽になったか危うくなったか | 書く量は楽（HTMLをそのまま書ける）。危うさは変わらない。エスケープしないのが既定で、`h()` を毎回付けるのは人任せ（day15の `print` と同じ）。モダンなテンプレート（Blade・JSX）は、既定でエスケープする側に変えた（ステップ3） |
| レンタルサーバーはなぜ広まり、何を犠牲にしたか | `.htaccess` で、管理者でなくても設定を変えられ、ファイルを置けば動く（ビルドもデプロイもない）から。犠牲は速さ（`AllowOverride All` は親を毎回探して約1.4倍遅い）と、1台を大勢で使う危うさ（制限を外せる・SSHなしなのでphpMyAdmin。ステップ1・11） |
| 3つの層で何が作られ捨てられるか。CGI・Goとどう違うか | 起動時: php.ini・OPcache・APCu（再起動まで）。子: fork（メモリの大半は親と共有）・持続的な接続。リクエスト: `$_GET` など・普通の接続（毎回捨てる）。CGIは3層とも毎回、Goは起動時に作って共有し続ける（ステップ5） |
| インデックスがないと遅くなるのはいつか。深い `OFFSET` はなぜ遅いか | 10万件で、インデックスなしの `WHERE name=` は17.8 ms、ありは0.017 ms。`OFFSET` は「n件読み飛ばす」が1件ずつたどるので、深いほど遅い（`OFFSET 99980` で10万行読む・23 ms）。キーセット（`WHERE id < ?`）は0.04 ms（ステップ6） |
| トランザクションのないMyISAMで、どこまで困らず済んだか | 1文の `INSERT`・`DELETE` なら困らない（掲示板の大半）。困るのは、2つの表にまたがる処理を途中で失敗した時（片方だけ残り、警告だけで気づけない）と、重い読み取り中に投稿が全部止まること（表全体のロック）。`COUNT(*)` はMyISAMが速い（ステップ7） |
| アップロードで、コードを置かれないための守りは | 3枚: 中身で判定（finfo）・名前を付け直す・置き場所でPHPを止める（`.htaccess` か、ドキュメントルートの外）。1枚では足りない（ポリグロットはfinfoを通るが、名前の付け直しで実行されない。ステップ9） |
