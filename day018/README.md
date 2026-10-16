# day18: MVCフレームワーク（Laravel / Rails / Django）で掲示板

Webスタックの変遷の4つ目（2000年代後半〜）。day15〜17で素のPHPで作ってきた掲示板を、**MVCフレームワーク**で組み直し、「規約で書く量が減る」代わりに「暗黙の魔法が増える」両面を見る。Laravelをフルに作り、Rails・Djangoは同じ掲示板の薄いスライス（一覧＋投稿）だけ作って、規約の違いを比べる。day14のGo（コンパイル言語）を基準線に置く。

## ステータス

完了（2026-10-15〜16）

## 位置づけ

- **Laravel = フル**（削除キー・ページング・CSRF・セッションまで）。day17のLEMP（nginx + PHP-FPM）にそのまま乗る
- **Rails / Django = 薄いスライス**（一覧表示＋投稿の2機能だけ）。どちらもPHP-FPMには乗らず、各自のアプリサーバー（Puma・Gunicorn）の前にnginxを置く（day14のGoと同じ構図）
- Docker Composeで手元だけ（`127.0.0.1`）。nginx は Laravel 8084・Rails 8085・Django 8086、MySQL 3309（1つの MySQL に `bbs`・`bbs_rails`・`bbs_django`）

## 進め方

6ステップ＋コードリーディング。1=Laravel（準備〜一覧）、コードリーディング（GET / の通り道）、2=Laravel（投稿・削除・CSRF・ページング）、3=Rails、4=Django、5=横並びの比較、6=まとめ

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

- **DBを使わないページでも、マイグレーション前は 500**: 新規作成のままの welcome ページを開くと `Table 'bbs.sessions' doesn't exist`。既定の `SESSION_DRIVER=database` で、全ページのミドルウェアがセッションを読むため。`/up`（ヘルスチェック）はセッションを通らず 200。`APP_DEBUG=true` のエラー画面は **970KB**（SQL・ホスト名・ファイルパス入り）
- **DBは必須ではない（接続は使う時まで張らない）**。既定が DB なのは `config/session.php` の `env('SESSION_DRIVER', 'database')`（cache・queue も `database`、DB本体は `sqlite`）。DB_HOST を存在しない名前にして、DBを使わないページ（一時的に足したルート）を開いた:

  | セッションの保存先 | DBを使わないページ | 一覧（DBを読む） | セッションの値（+1 を3回） |
  |---|---|---|---|
  | `database`（既定） | 500 | 500 | 1→2→3 |
  | `file`（day16/17 の PHP 既定と同じ） | **200** | 500 | 1→2→3（`storage/framework/sessions/` にファイル） |
  | `cookie` | — | — | 1→2→3（暗号化してブラウザ側に持つ） |
  | `array`（メモリ） | **200** | 500 | **1→1→1**（リクエストの終わりで消える） |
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

## コードリーディング: GET / の1リクエストの通り道

`vendor/laravel/framework/src/Illuminate/` の下を、コントローラで取ったスタックトレース（コントローラまで **40段以上**）を1本の線にして読んだ。順番はコードではなく**クラス名の配列**（`Foundation/Configuration/Middleware.php` の 451〜463行・485〜491行）に書いてあり、`Pipeline::then()` が `array_reduce(array_reverse(...))` で関数の入れ子（玉ねぎ）に組む。各ミドルウェアは `$next($request)` より前が行き・後が帰り。

```
public/index.php → Application::handleRequest → Http\Kernel::handle
  ├ bootstrap(): .env → config → 例外 → ファサード → プロバイダ登録 → 起動（毎リクエスト）
  ├ グローバル: TrustProxies → HandleCors → メンテ → ValidatePostSize → TrimStrings → ConvertEmptyStringsToNull
  └ Router::dispatch → RouteCollection::match（上から順、最初に当たったもの）
      └ web: EncryptCookies → StartSession → ShareErrors → PreventRequestForgery → SubstituteBindings
          └ PostController::index → Eloquent → Blade → 帰りでセッション保存・Cookie
```

**1リクエストの段階ごと**（`index.php` に一時的に計測を入れた。2回目・別のPID）: autoload 57ファイル 0.5ms → bootstrap/app.php 96・1.0ms → bootstrappers 後 **383**・4.7ms → ルート決定 412・5.0ms → 送信後 572・10.5ms。`hasBeenBootstrapped()` で飛ばす作りだが、PHP-FPM は毎回状態を捨てるので**毎回組み立て直す**（Rails の Puma・Django の Gunicorn・Go の `main` は起動時に1回）。

| 書いていないのに起きること | コードの場所 | 実測・day17 との対応 |
|---|---|---|
| 前後の空白を取る | `TrimStrings` → `Str::trim`（`Support/Str.php:1717`） | `/u` の `\s` で全角も取る（day17 の `strip()` と同じ） |
| 空の入力が `null` になる | `ConvertEmptyStringsToNull` | day17 の `$name === ''` は当たらなくなる |
| セッション（PHP の `session_start()` は使わない） | `StartSession.php:109-131`・`Session/Store.php` | 値は JSON で DB に。Cookie は `EncryptCookies` で暗号化（342文字。DB の ID は40文字）。期限切れの掃除は 2/100 のくじ |
| CSRF のトークン | `Store.php:102`（なければ作る）・`PreventRequestForgery.php:168`（`hash_equals`） | day17 と同じ比べ方。不一致は **419** |
| CSRF をヘッダーで通す（Laravel 13） | `PreventRequestForgery.php:143` `hasValidOrigin` | トークンなしでも `Sec-Fetch-Site: same-origin` なら 200、`cross-site`・`same-site` は 419 |
| web ミドルウェアが付く | `ApplicationBuilder.php:261` `Route::middleware('web')->group($web)` | ファイル名ではなく `bootstrap/app.php` の `web:` で決まる |
| 同じ URI のルートを2回書く | `RouteCollection.php:73-81`（メソッド＋URI が配列のキー） | **後の方が黙って勝つ**（Go の ServeMux は panic） |
| `/p/{id}` の後に `/p/new` | `AbstractRouteCollection.php:83-92`（foreach で最初の一致） | `/p/new` は `{id}=new` に吸われる（day17 の nginx の正規表現 location と同じ） |
| テーブル名 | `Eloquent/Model.php:2347` `Str::snake(Str::pluralStudly(クラス名))` | `Post` → `posts` |
| `Post::orderByDesc()` が動く | `Model::__callStatic` → `__call` → `Eloquent\Builder::__call` → `Query\Builder` | Model にも Eloquent\Builder にもないメソッドを、マジックメソッドで2段転送 |
| DB への接続は使う時 | `Connection.php:1311-1313`（`$pdo` が Closure なら呼ぶ） | クエリの前は Closure、`get()` の後に `Pdo\Mysql`。`EMULATE_PREPARES=false`（day17 の `db.php` と同じ） |
| `select *` | `Query\Builder` の既定の列 | 一覧でも `delete_key_hash` まで読む（day17 は列を指定していた） |
| 列がプロパティになる | `HasAttributes::getAttribute`（485行） | `property_exists($p,'name')` は false。**ない列 `$p->no_such_col` は黙って null** |
| created_at を入れる・日時にする | `HasTimestamps::updateTimestamps`（87行）・`getDates`（`HasAttributes.php:1673`） | INSERT に `updated_at, created_at` が足される。読むと `Carbon` |
| `view('posts.index')` のファイル | `FileViewFinder.php:147` `.` → `/` に変え、`blade.php`・`php`・`css`・`html` の順に探す | |
| Blade の変換とキャッシュ | `Compiler.php:105-126`（元のファイルの更新日時 ≥ 変換後なら作り直す）・`BladeCompiler.php:44` `e(%s)` | 変換後は `storage/framework/views/<xxh128>.php`。2回目は作り直さず、`touch` すると作り直す。`extract($data)` して `require`（`Filesystem.php:114`） |

## ステップ2: Laravel（投稿・削除・CSRF・ページング）

day17 の bbs.php 1つ（GET/POST と `action=delete` を if で分岐）を、`GET /`・`POST /posts`・`DELETE /posts` の3ルートに分けた（[routes/web.php](laravel/routes/web.php)・[PostController.php](laravel/app/Http/Controllers/PostController.php)・[index.blade.php](laravel/resources/views/posts/index.blade.php)）。フォームは `@csrf`（`_token`）と `@method('DELETE')`（`_method`）を足すだけ。コメントと空行を除くと、day17 の bbs.php + db.php **153行 → 約128行**（5ファイル）。

| day17 で書いていたもの | Laravel で | 実測 |
|---|---|---|
| `strip()`・空なら名無しさん | `TrimStrings` + `ConvertEmptyStringsToNull` → `$v['name'] ?? '名無しさん'` | 全角の空白だけの本文は「本文を入れてください」 |
| `mb_strlen` の上限・必須 | `validate(['body' => ['required','string','max:500']])` | 500文字（全角）は通り、501文字は弾く |
| `form_string()`（配列なら空） | `string` ルール | 弾くが、**再表示の `{{ old('name') }}` が配列を受けて TypeError → 500**。ビューで `is_string` を確かめた |
| `mb_check_encoding` → 400 | **ない**。そのままだと MySQL の `1366 Incorrect string value` で 500 | `mb_check_encoding($request->all(), 'UTF-8')` を足して 400 |
| `CONTENT_LENGTH > 10KB` → 413 | `ValidatePostSize` は `post_max_size`（8M）だけ | `abort_if(... > 10_000, 413)` を足した |
| CSRF の照合 → 403 | `@csrf` と `PreventRequestForgery` | トークンなしは **419** |
| `password_hash` / `password_verify` | `Hash::make` / `Hash::check` | どちらも `$2y$12$`（bcrypt・コスト12）。空のハッシュには両方 false（`BcryptHasher.php:84`） |
| エラー画面（400/403） | `validate()` が**前のページへ 302**、エラーと入力をセッションに入れ、次の表示で `$errors`・`old()` | 状態コードが 4xx でなくなる。メッセージを書かない規則は英語の既定文（`The name field must be a string.`） |
| PRG は 303 | `to_route(..., status: 303)` | 既定の `redirect()` は 302 |
| `?before=ID` のキーセット | `cursorPaginate(20)` | SQL は同じ `where (id < ?) order by id desc limit 21`（1件多く読む） |

- **カーソルは署名なしの base64 JSON**（`?cursor=` → `{"id":33,"_pointsToNextItems":true}`）。書き換えても値はバインドされるので SQL インジェクションにはならない（`"1) or (1=1"` は0件）。JSON でなければ無視して最新が出るが、**`id` のない JSON だと `UnexpectedValueException`（`Pagination/Cursor.php:48`）で 500**。`cursorPaginate` に `null` を渡すとリクエストから読み直す（`BuildsQueries.php:481-484`）ので、おかしな値はリクエストから消して最新を出すようにした
- **ROLLBACK しても AUTO_INCREMENT は戻らない**: コードリーディングの tinker で INSERT → ROLLBACK した分で id 4 が欠番になり、次の投稿は 5 から
- **`select *` をやめた**: 一覧は `select(['id','name','body','created_at'])`。削除キーのハッシュを一覧の表示で読まない
- **一括代入（`Post::create([...])`）は `$fillable` に書いた列だけ**。`$fillable` がないと `MassAssignmentException`（`Add [name] to fillable property`）。書いてあると、外の列（`id=999`・`created_at=2000-01-01` を混ぜた）は**黙って捨てる**（id は 54・日時は今）。day17 は「SQL に書いた列だけ入る」ので、この仕組み自体が要らなかった

## ステップ3: Rails（一覧＋投稿の薄いスライス）

**Ruby 4.0.7・Rails 8.1.4**。[rails.Dockerfile](rails.Dockerfile)（`ruby:4.0-slim` + build-essential・libyaml-dev・libssl-dev）で `rails new . --database=trilogy --skip-git --skip-docker --skip-kamal --skip-javascript …`。gem は名前付きボリュームに置き、`bundle install` は `docker compose run`。trilogy のビルドには openssl のヘッダー（`libssl-dev`）が要った。`--skip-git` だと `.gitignore` も作られないので手で置いた（`config/master.key` を入れないため）。同じ MySQL に `bbs_rails` を作り、ユーザーの分け方は Laravel と同じ（`DATABASE_URL` を migrate の時だけ `bbs_migrate` に差し替える）。

```sh
docker compose up -d rails web-rails        # nginx 8085 → Puma 3000（外には出さない）
docker compose exec rails bin/rails generate model Post 'name:string{30}' 'body:string{500}'
docker compose exec -e DATABASE_URL=trilogy://bbs_migrate:migrate-pass@db/bbs_rails rails bin/rails db:migrate
```

**つなぎ方**: nginx は FastCGI ではなく HTTP のまま `proxy_pass http://rails:3000`（[nginx/rails.conf](nginx/rails.conf)。day14 の Go の前に置いた形と同じ）。Puma は**1プロセス・3スレッド**（RSS 136MB）で、起動時に1回アプリを組み立てる。PHP-FPM のコンテナは 44MB。開発モードの表示は 16ms 前後（`X-Runtime` 14ms）。Rack の env には `GATEWAY_INTERFACE: "CGI/1.2"` が残っている（day15 の CGI の変数名）。

書いたのは5ファイル（[routes.rb](rails/config/routes.rb)・[posts_controller.rb](rails/app/controllers/posts_controller.rb)・[post.rb](rails/app/models/post.rb)・[index.html.erb](rails/app/views/posts/index.html.erb)・マイグレーション）、コメントと空行を除いて64行。`generate` はテストとフィクスチャのファイルも作る。

| | Laravel | Rails（実測） |
|---|---|---|
| マイグレーション前の 500 | `sessions` がない（全ページでセッションを読む） | `schema_migrations` を作ろうとして `CREATE command denied`（開発モードの、未実行のマイグレーションの確認） |
| migrate でできるテーブル | 10（users・cache・jobs など） | 3（posts・schema_migrations・ar_internal_metadata）。`db/schema.rb` も書き出す |
| id・日時・照合順序 | BIGINT UNSIGNED・`TIMESTAMP NULL`・unicode_ci | BIGINT（符号あり）・`DATETIME(6) NOT NULL`・サーバーの既定 0900_ai_ci |
| セッション | DB | **暗号化した Cookie**（`_app_session`）。DB は使わない |
| 前後の空白 | `TrimStrings`（全角も） | **既定ではない**。Ruby の `strip` は全角を取らないので、`normalizes` で `[[:space:]]` を取った |
| 受け取る項目 | `$fillable`（外の列は黙って捨てる） | `params.expect(post: [:name, :body])`。`post` がないと **400**（`ParameterMissing`）。`post[name][]=x` は**黙って捨て**、名無しさんで保存（303） |
| 検証エラー | 302 で戻し、次の表示で `$errors`・`old()` | **同じリクエストで描き直して 422**。`full_messages` は英語の列名を前に付ける（`Body を入れてください`） |
| 不正な UTF-8 | 確かめない（MySQL の 1366 で 500） | **400**（`ActionController::BadRequest`） |
| CSRF | 419。`Sec-Fetch-Site: same-origin` ならトークンなしで通る | **422**（`InvalidAuthenticityToken`）。`same-origin` でも通らない |
| テンプレートのエスケープ | `{{ }}` → `e()`。外すのは `{!! !!}`・素の `<?= ?>` | `<%= %>` → `@output_buffer.append=`（エスケープ）。外すのは `<%== %>`（`safe_expr_append=`）・`raw`・`.html_safe` |

- **`simple_format` はエスケープではなくサニタイズ（許可リスト）**: `<b>b</b> <script>s</script> <a href="javascript:…" onclick=…>` は `<b>b</b> s <a>a</a>` になる（`<b>` は残る）。day17 の `nl2br(h())` と同じにするには `safe_join(body.split("\n"), tag.br)`
- **ERB のコメント `<%# … %>` の中に `%>` を書くと、そこでコメントが終わる**（残りが HTML に出た）。開発モードは HTML に `<!-- BEGIN app/views/posts/index.html.erb -->` とビューのパスを書く（`annotate_rendered_view_with_filenames`）
- **規約で決まるもの**: `resources :posts, only: [:index, :create]` で `GET/POST /posts`。アクション名から `app/views/posts/index.html.erb`、それを `layouts/application.html.erb` に埋め込む（どちらも書いていない）。列はモデルに書かず、起動後にテーブル定義を読む
- **`allow_browser versions: :modern`**（ApplicationController の既定）: 古い Chrome 80 の User-Agent は **406**。curl や Chrome 140 は 200

## ステップ4: Django（一覧＋投稿の薄いスライス）

**Python 3.14.8・Django 6.1.2・Gunicorn 26.2.0・mysqlclient 2.3.0**（[django.Dockerfile](django.Dockerfile)。mysqlclient のビルドに build-essential・pkg-config・default-libmysqlclient-dev）。`django-admin startproject bbs .` → `python manage.py startapp posts`。nginx（8086）→ Gunicorn（8000）を HTTP でつなぐ（[nginx/django.conf](nginx/django.conf)。Rails と同じ形）。

```sh
docker compose up -d --build django web-django
docker compose exec django python manage.py makemigrations posts
docker compose exec -e DB_USER=bbs_migrate -e DB_PASSWORD=migrate-pass django python manage.py migrate
```

**新規作成のままだと `SECRET_KEY` が `settings.py` に直接書かれる**（`django-insecure-…`。Laravel は `.env`、Rails は `master.key` で、どちらも git の外）。Django は環境変数を自分では読まないので、`settings.py` で `os.environ` から鍵・DB の接続先・`DEBUG` を読むように書き換えた。`.gitignore` も作られない（`__pycache__/` が最初からできる）。ミドルウェアの並びは `settings.py` の `MIDDLEWARE` にそのまま書いてある（Laravel はフレームワークの中、Rails は既定で隠れている）。

書いたのは6ファイル（[models.py](django/posts/models.py)・[forms.py](django/posts/forms.py)・[views.py](django/posts/views.py)・[posts/urls.py](django/posts/urls.py)・[bbs/urls.py](django/bbs/urls.py)・[index.html](django/posts/templates/posts/index.html)）、コメントと空行を除いて73行（＋ settings.py の書き換え）。

| | Laravel | Rails | Django（実測） |
|---|---|---|---|
| マイグレーション前 | 500（`sessions`） | 500（`schema_migrations`） | **200**（ようこそ画面。セッションを使うまで DB を読まない） |
| マイグレーションの向き | 手で書く → モデルは DB を読む | 手で書く → モデルは DB を読む | **モデルに列を書く → `makemigrations` が差分から作る**。`sqlmigrate` で SQL が見える |
| できるテーブル | 10 | 3 | 11（auth・admin・sessions など）。テーブル名は `posts_post`（アプリ名_クラス名） |
| アプリサーバー | PHP-FPM（44MB） | Puma 1プロセス・3スレッド（136MB） | Gunicorn 親1 + **ワーカー2プロセス**（各 48MB、計 88MB）。表示は **5ms 前後** |
| 前後の空白 | `TrimStrings`（全角も） | なし | フォームの `CharField(strip=True)`。Python の `str.strip()` は**全角も取る** |
| 同じ名前を2回（`name=a&name=b`） | — | — | **後の値**（`b`）。`name[]=x` は別の名前として無視 |
| 検証エラー | 302 → 次の表示 | 422 で描き直す | **200 で描き直す**（`render` の既定） |
| 不正な UTF-8 | 500（MySQL）→ 400 に直した | 400 | **エラーにならず文字化けして保存**。生のバイトは Latin-1 として読み直し（`ÿþ`）、`%FF` は `�`（`django/http/request.py:609-615`） |
| CSRF | 419（`same-origin` で通る） | 422 | **403**（`same-origin` でも通らない）。Cookie の `csrftoken` とフォームの値の両方が要る |
| タイムゾーン | `->timezone()` を書く | `in_time_zone` を書く | `USE_TZ` + `TIME_ZONE` で**テンプレートが自動で日本時間**（DB は UTC） |
| エスケープ | `{{ }}`。外すのは `{!! !!}`・`<?= ?>` | `<%= %>`。外すのは `<%==`・`raw`・`html_safe` | `{{ }}`。外すのは `\|safe`・`mark_safe()`・`{% autoescape off %}`。`linebreaksbr` は先にエスケープする |
| ないものを参照 | `$p->no_such_col` → null | — | `{{ typo_var }}`・`{{ x.no_such }}` → **空文字**（エラーにならない） |

- **メソッドの振り分けを自分で書く**: `path('', views.index)` は GET も POST も同じ関数に渡し、`if request.method == 'POST'` で分ける（day17 の bbs.php と同じ形）。テンプレートは `INSTALLED_APPS` の順に各アプリの `templates/` を探す（`'posts'` を書き足さないと見つからない）

## ステップ5: 横並びの比較

各ステップの表に入れなかった、全体の比較と、3つの実験（どれも確認後に元に戻した）。

| | day17（素のPHP） | Laravel 13 | Rails 8.1 | Django 6.1 |
|---|---|---|---|---|
| nginx の後ろ | PHP-FPM（FastCGI） | PHP-FPM（FastCGI。入口は index.php 1つ） | Puma（HTTP） | Gunicorn（HTTP） |
| 組み立て | 毎回（ファイル1つ） | 毎回（約570ファイル） | 起動時に1回 | 起動時に1回（ワーカーごと） |
| URL の振り分け | ファイル名 + nginx | `routes/web.php`（メソッド + URI） | `routes.rb`（`resources`） | `urls.py` + 関数の中の `if request.method` |
| 列の正本 | SQL | マイグレーション（モデルは DB を読む） | マイグレーション（同じ） | **モデル**（マイグレーションを生成） |
| 秘密の鍵 | — | `.env`（git の外） | `master.key`（git の外） | **`settings.py` に直書き**（手で環境変数に） |
| 検証エラー / CSRF | 400 / 403 | 302 / 419 | 422 / 422 | 200 / 403 |
| 書いた行（コメント・空行除く） | 153 | 約128（削除・ページング込み） | 64（一覧＋投稿） | 73（同じ） |

**同じ打ち間違い（`name` → `nmae`）はいつ分かるか**:

| | コントローラ / ビュー関数 | テンプレート | 実行せずに |
|---|---|---|---|
| Laravel | **黙って null**（200） | **黙って空**（200） | Larastan（level 5）が `->nmae` を2か所とも検出。`create(['nmae' => …])` の配列のキーは検出しない |
| Laravel + `Model::shouldBeStrict()` | 500（`The attribute [nmae] either does not exist…`） | 500 | — |
| Rails | 500（`undefined method 'nmae' for an instance of Post`） | 500（同じ） | 既定の Gemfile に型検査の道具はない |
| Django | 500（`AttributeError`） | **黙って空**（200） | mypy だけ: 検出なし。django-stubs を足すと `Post.objects.get()` の結果は検出、`form.save()` の結果（Any）は検出しない |
| Go（day14 の基準線） | — | — | `go build` が打ち間違い・未使用の import・未使用の変数の3つとも止める |

**デバッグ用のコードを残すと**:

| 残したもの | 結果 |
|---|---|
| Laravel `dump()` | 200。ページの先頭にダンプが出る |
| Laravel `dd()` | 500 でダンプ。**`APP_DEBUG=false`・`APP_ENV=production` でも投稿の中身を出す**（17KB） |
| Rails `debugger`（開発モード） | `(rdbg)` で入力を待ち、EOF で **Puma のプロセスごと終了**（Exited 0）。以後サイト全体が 502。`debug` gem は Gemfile の `development, test` のグループだけ |
| Django `breakpoint()` | pdb が `SystemExit` → そのリクエストだけ 500。ワーカーが複数なのでサイトは動き続ける |

**項目（題名、50文字・任意）を1つ足す**: 3つとも**手で直すのは4か所**（マイグレーション または モデル・受け取る項目・ビューのフォームと表示・一覧の列の指定）。違いは生成されるもの:

| | 手で直したファイル | 生成されたもの |
|---|---|---|
| Laravel | モデル（`$fillable`）・コントローラ（検証・保存・列）・Blade | `make:migration` の空のひな形（中身は手で書く） |
| Rails | コントローラ（`expect`・列）・モデル（検証）・ERB | `generate migration AddTitleToPosts title:string{50}` が**名前から `add_column` まで書く**。`db/schema.rb` も更新 |
| Django | モデル・フォーム（`fields`）・ビュー（列）・テンプレート | `makemigrations` がマイグレーションを丸ごと |

**エスケープを外す書き方（検索して見る所）**: Blade `{!!`・`<?=` / ERB `<%==`・`raw`・`html_safe`・（サニタイズの）`simple_format` / Django `|safe`・`mark_safe`・`autoescape off`。

## ステップ6: まとめ

### 素のPHP → MVCフレームワーク

フレームワークの中身の多くは、day15〜17 で自分で書いていたものと1対1で対応した（`strip()` → `TrimStrings`、`$_SESSION['csrf']` と `hash_equals` → `Store::start` と `tokensMatch`、nginx の location の順 → `RouteCollection` の foreach、`db()` の PDO の設定 → `Connector::$options`、`h()` → `e()`、上半分と下半分 → `extract` して `require`）。新しい仕組みが増えたのではなく、**書いていたものが配列・マジックメソッド・規約の奥に移った**。

| | 楽になった | 追いにくくなった・新しい落とし穴 |
|---|---|---|
| 振り分け | メソッド + URI で書ける。404・405 が自動 | 同じ URI は黙って上書き（Laravel）。順番で結果が変わるのは nginx の location と同じ |
| 入力 | 空白・空・必須・文字数を宣言で書ける | 空が null になる（Laravel）。配列は黙って捨てる（Rails）。不正な UTF-8 は 500（Laravel）・文字化けして保存（Django） |
| CSRF・セッション | `@csrf`・`form_with`・`{% csrf_token %}` の1つで済む | 状態コードがバラバラ（419・422・403）。Laravel 13 は `Sec-Fetch-Site` でトークンなしでも通す |
| エスケープ | 3つとも既定でエスケープ | 外し方がそれぞれ3つ前後。`simple_format` はサニタイズで `<b>` を残す |
| DB | マイグレーション・日時・一括代入の守り | 既定の型と照合順序が day17 と違う。ない列は null（Laravel）・テンプレートでは空（Laravel・Django） |
| 流れ | 書くのは5〜6ファイル・64〜128行 | コントローラまで40段以上、約570ファイル（Laravel）。F12 はファサードとマジックメソッドで止まる |

**次の時代へ**: Rails・Django は「アプリが常駐し、nginx が HTTP で前に立つ」形で、day14 の Go と同じだった。MEAN/MERN（Node.js）も同じ形で、言語がブラウザと同じ JavaScript になる。サーバーが JSON を返し、HTML を組み立てる（＝エスケープする）場所がブラウザに移る。

## 確かめたいこと（着手前に書いたもの）と結果

| 確かめたいこと | 結果 |
|---|---|
| 素のPHP（day16/17）から、規約で何が消えるか（ルーティング・ID・エスケープ・CSRF・検証） | ルーティング・エスケープ・CSRF・空白と文字数の検証は消えた。UTF-8 の検証・10KB の上限・配列の再表示・カーソルの検証は残り、書き足した（2） |
| 「書いてないのに動く」おまじないは各フレームワークにどれだけあるか。追えなくなるのはどこか | 表の16項目（コードリーディング）。追えなくなるのは、ミドルウェアの並び（クラス名の配列）とマジックメソッドの転送（F12 が止まる） |
| デバッグ用のコードが紛れ込み・残る余地は。コンパイル言語（Go）なら弾けるか | 3つとも残っても動く。`dd()` は本番の設定でも中身を出し、`debugger` は Puma ごと止める。Go は未使用の変数・import を弾くが、表示のデバッグは弾かない（5） |
| テンプレートは既定でエスケープするか（day16のXSSの続き） | 3つともする。外し方は Blade `{!!`・`<?=`、ERB `<%==`・`raw`・`html_safe`、Django `\|safe`・`mark_safe`・`autoescape off`（1・3・4） |
| Rails/DjangoはなぜPHP-FPMに乗らないか。アプリサーバー＋nginxはday14のGoとどう同じか | PHP-FPM は PHP を FastCGI で動かすもの。Puma・Gunicorn は自分で HTTP を受ける常駐プロセスで、nginx は `proxy_pass` するだけ（Go と同じ）。組み立ては起動時に1回（3・4） |
| 同じ変更（項目を足す）の手数は、フレームワークで何ファイルか | 3つとも手で4か所。違いはマイグレーションの生成（Laravel はひな形、Rails は名前から中身、Django は丸ごと）（5） |
| 型は、いつエラーに気づけるか（PHP strict_types / Ruby動的 / Python型ヒント＋mypy / Go） | 型の有無より、黙って続ける設計かで決まる。Laravel は null（strict で 500、Larastan で検出）、Rails は必ず 500、Django はビューは 500・テンプレートは空（mypy はスタブ次第）、Go はビルドで止まる（5） |

## 後片付け

- `docker compose down` でコンテナを消した（ボリューム `db-data`・`rails-bundle` は残す。消すなら `down -v`）。手で作ったイメージ `day18-rails-base`・実験に使った `golang:1.26-alpine` は消した
- 実験で一時的に入れたもの（ルート・ビュー・打ち間違い・デバッグ用のコード・題名の列とマイグレーション・Larastan・mypy・MySQL の general_log）は、確認後すべて元に戻した
- 記録として残す: `compose.yaml`・`nginx/`（3つの前段）・`php/Dockerfile`・`rails.Dockerfile`・`django.Dockerfile`・`db/init/01_users.sql`・`laravel/`・`rails/`・`django/`
