# day18: MVCフレームワーク（Laravel / Rails / Django）で掲示板

Webスタックの変遷の4つ目（2000年代後半〜）。day15〜17で素のPHPで作ってきた掲示板を、**MVCフレームワーク**で組み直し、「規約で書く量が減る」代わりに「暗黙の魔法が増える」両面を見る。Laravelをフルに作り、Rails・Djangoは同じ掲示板の薄いスライス（一覧＋投稿）だけ作って、規約の違いを比べる。仕事のC# MVC（ASP.NET）、移行中のPython FastAPI、day14のGo（コンパイル言語）を基準線に置く。

## ステータス

進行中（2026-10-15〜）。じっくり進めるので、2日以上に分けてもよい

## 位置づけ

- **Laravel = フル**（削除キー・ページング・CSRF・セッションまで）。day17のLEMP（nginx + PHP-FPM）にそのまま乗る
- **Rails / Django = 薄いスライス**（一覧表示＋投稿の2機能だけ）。規約の違いを体感し比較表を埋めるのが目的。**どちらもPHP-FPMには乗らず、各自のアプリサーバー**（RailsはPuma、DjangoはGunicorn/uvicorn）の前にnginxを置く＝day17の締め「アプリを独立した常駐プロセスにし、nginxを前段に置く」の実例（day14のGoと同じ構図）
- 3言語（PHP / Ruby / Python）・3つのORM・3つのテンプレートを、同じ1機能で横並びにする
- Docker Composeで手元だけ。ポートはday16（8081）・day17（8083）と重ならないようにずらす

## 見る観点（day14〜17とこの日の問題意識）

- **暗黙の規約・おまじないの棚卸し**: 「書いてないのに動く」を各フレームワークで書き出す（命名でルーティング/クラスが決まる、設定ファイルの暗黙の探索、PHPの`?>`省略など）。規約＝楽と、規約＝追えない、の両面。Goの明示性と対比する
- **デバッグコードが紛れ込む/残る余地**: `dd()`（Laravel）・`binding.pry`（Rails）・`print`/`breakpoint()`（Django）。動的言語は消し忘れても動く。コンパイルで弾ける（Goの未使用import/変数）かと比べる
- **型と、いつエラーに気づけるか**: PHP（`declare(strict_types=1)`）・Ruby（動的）・Python（型ヒント＋mypy）。移行中のFastAPI（型ヒント駆動）との関係も。day14のGo（コンパイルで弾く）が基準線
- **テンプレートの既定エスケープ**: Blade・ERB・Djangoテンプレートは既定でエスケープするか（day16のXSS＝素のPHPは人任せ、の続き）
- **同じ変更の手数**: 「項目を1つ足す」「認証を入れる」を、各フレームワークで何ファイル直すか

## 進め方（案）

1. **Laravel（準備〜一覧）**: `composer`でプロジェクト作成、day17のnginx+PHP-FPMに乗せる。ルーティング（`routes/web.php`）・コントローラ・Blade。MySQLにマイグレーションでテーブルを作る
2. **Laravel（投稿・削除・CSRF・ページング）**: Eloquent（ORM）での保存・取得、`@csrf`、`password_hash`相当、バリデーション。素のPHP（day16/17）と「何が規約で消えたか」を数える
3. **Rails（薄いスライス）**: `rails new`、scaffold的に一覧＋投稿だけ。ActiveRecord・ERB・マイグレーション・CSRFの既定。Puma＋nginx
4. **Django（薄いスライス）**: `django-admin`、一覧＋投稿だけ。Django ORM・テンプレート・マイグレーション・CSRFの既定。Gunicorn/uvicorn＋nginx。FastAPIとの違いにも触れる
5. **横並び比較**: ルーティング・ORM・テンプレートのエスケープ・マイグレーション・CSRF・プロジェクト構成・同じ機能の行数・アプリサーバーとnginxのつなぎ方を表に。暗黙の規約/おまじないの棚卸し。デバッグコードの残る余地・型でいつ気づけるか
6. **まとめ**: 素のPHP（day16/17）・Go（day14）・C# MVC（ASP.NET）・FastAPIと並べて、規約で楽になったもの・隠れて追いにくくなったもの。次の時代（MEAN/MERN）への橋渡し

## ステップ1: Laravel（準備〜一覧）

`composer:2` のコンテナで `create-project laravel/laravel laravel`（手元にPHP/Composerは入れない）。**Laravel 13.36**（PHP ^8.3）、`vendor/` は 69MB・PHPファイル 8,139 個（`.gitignore` 済み）。day17 と同じ nginx + PHP-FPM（php:8.5-fpm + pdo_mysql だけ）+ MySQL 9.7 を `compose.yaml` で立て、ポートは 8084・3309。

```sh
docker compose up -d --build
docker compose exec php php artisan make:model Post --migration --controller
docker compose exec -e DB_USERNAME=bbs_migrate -e DB_PASSWORD=migrate-pass php php artisan migrate
docker compose exec php php artisan db:seed --class=PostSeeder
```

**nginx（[nginx/laravel.conf](nginx/laravel.conf)）**: root は `laravel/public`（アプリ本体はその1つ上で、URLから見えない）。`try_files $uri $uri/ /index.php?$query_string` で、実在しないURLは全部 `index.php` へ。PHP-FPM に渡すのは `location = /index.php` だけ、他の `.php` は 404。day17 の「`.php` ごとに入口」から「**入口は1つ（フロントコントローラー）、URLの振り分けは `routes/web.php`**」に変わった。

**接続先**: `.env` は書き換えず、Compose の `environment` で `DB_CONNECTION=mysql` などを渡す（Laravel は既にある環境変数を `.env` で上書きしない。公式イメージの PHP-FPM は `clear_env = no`）。DBユーザーは2つに分けた（[db/init/01_users.sql](db/init/01_users.sql)）:

| ユーザー | 権限 | 使う場面 |
|---|---|---|
| `bbs_migrate` | `ALL ON bbs.*` | `artisan migrate` の時だけ環境変数で差し替える |
| `bbs_app` | `SELECT, INSERT, UPDATE, DELETE` | 常時。day17 になかった **UPDATE は既定のセッション（DB保存）に要る** |

`bbs_app` のまま migrate すると `CREATE command denied ... for table 'migrations'` で止まる。

### 分かったこと

- **DBを使わないページでも、マイグレーション前は 500**: 新規作成のままの welcome ページを開くと `Table 'bbs.sessions' doesn't exist`。既定の `SESSION_DRIVER=database` で、全ページのミドルウェアがセッションを読むため。`/up`（ヘルスチェック）はセッションを通らず 200。`APP_DEBUG=true` のエラー画面は **970KB**（SQL・ホスト名・ファイルパス入り）
- **DBは必須ではない（接続は使う時まで張らない）**。既定が DB なのは `config/session.php` の `env('SESSION_DRIVER', 'database')`（cache・queue も `database`、DB本体は `sqlite`）。DB_HOST を存在しない名前にして、DBを使わないページ（一時的に足したルート）を開いた:

  | セッションの保存先 | DBを使わないページ | 一覧（DBを読む） | セッションの値（+1 を3回） |
  |---|---|---|---|
  | `database`（既定） | 500 | 500 | 1→2→3 |
  | `file`（day16/17 の PHP 既定と同じ） | **200** | 500 | 1→2→3（`storage/framework/sessions/` にファイル） |
  | `cookie` | — | — | 1→2→3（暗号化してブラウザ側に持つ） |
  | `array`（メモリ） | **200** | 500 | **1→1→1**（リクエストの終わりで消える） |

  メモリに置けないのは、PHP-FPM がリクエストごとに変数を捨てる（day16/17 の per-request）から。既定が DB なのは、Redis などを別に立てずに、複数のプロセス・サーバーで共有できる置き場所だから（MySQL のエンジンを選べたのと同じく、`SESSION_DRIVER` で選ぶ）
- **migrate で 10 テーブル**: posts のほかに users・sessions・cache・jobs など、既定の機能の分が一緒にできる
- **できたテーブルは Laravel の既定**（day17 の手書きの SQL との違い）:

  | | day17（SQLで手書き） | day18（マイグレーション） |
  |---|---|---|
  | id | `INT UNSIGNED` | `BIGINT UNSIGNED`（`$table->id()`） |
  | 照合順序 | サーバーの既定 `utf8mb4_0900_ai_ci` | `utf8mb4_unicode_ci`（`config/database.php` が指定） |
  | created_at | `DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP` | `TIMESTAMP NULL DEFAULT NULL`（DBは入れず、**Eloquent が保存の時に入れる**）＋ `updated_at` |

- **規約で消えたもの（書いていないのに決まる）**: `class Post extends Model` だけで、テーブル `posts`・主キー `id`・`created_at/updated_at` の自動の記録が決まる。`$p->created_at` は文字列ではなく日時のオブジェクト（Carbon）で返り、day17 の `jst()` は `->timezone('Asia/Tokyo')` 1つになった。`route:list` には自分で書いていない `storage/{path}`（GET と **PUT**）・`up` のルートも出る
- **テンプレートは既定でエスケープ**: `{{ }}` は htmlspecialchars を通す（day16/17 の `h()` が要らない）。`<script>` の投稿は `&lt;script&gt;` で出た。エスケープしないのは `{!! !!}` と明示した時だけ。`nl2br` は `{!! nl2br(e($p->body)) !!}` と、先に `e()` してから。PHP の仕様を変えたのではなく、**Blade という別の書き方を PHP に変換している**。変換後（`storage/framework/views/`）は `{{ $x }}` → `<?php echo e($x); ?>`、`{!! $x !!}` → `<?php echo $x; ?>`。`e()` は `vendor/.../Support/helpers.php` の `htmlspecialchars(..., ENT_QUOTES | ENT_SUBSTITUTE, 'UTF-8')`。同じ `.blade.php` の中でも、素の `<?= $x ?>` は**そのまま（エスケープされない）**。`Htmlable` を実装したオブジェクトも `e()` を素通りする
- **自分で書いた量と、裏で動く量**: 一覧のために書いたのは5ファイル・80行（ルート7・コントローラ18・モデル11・Blade 18・マイグレーション26）。1回の表示で読み込まれるPHPファイルは **約550個**、ピークのメモリ 1.1MB、`LARAVEL_START` から表示まで初回 122ms・2回目以降 **8ms 前後**（OPcache が効いている）
- **Cookieなしのリクエストは毎回セッションを作る**: Cookie を返さない curl で6回開くと sessions テーブルに6行（day16/17 の `session_start()` のファイルと同じ）。応答には `laravel-session` と `XSRF-TOKEN` の Cookie が付く

## 確かめたいこと（着手前に書いたもの）

| 確かめたいこと | 結果 |
|---|---|
| 素のPHP（day16/17）から、規約で何が消えるか（ルーティング・ID・エスケープ・CSRF・検証） | |
| 「書いてないのに動く」おまじないは各フレームワークにどれだけあるか。追えなくなるのはどこか | |
| デバッグ用のコードが紛れ込み・残る余地は。コンパイル言語（Go）なら弾けるか | |
| テンプレートは既定でエスケープするか（day16のXSSの続き） | |
| Rails/DjangoはなぜPHP-FPMに乗らないか。アプリサーバー＋nginxはday14のGoとどう同じか | |
| 同じ変更（項目を足す/認証を入れる）の手数は、フレームワークで何ファイルか | |
| 型は、いつエラーに気づけるか（PHP strict_types / Ruby動的 / Python型ヒント＋mypy / Go） | |
