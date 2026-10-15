# PHP 8.5 の PHP-FPM（公式イメージ）。Webサーバーは入っていない。nginx から FastCGI（9000番）で頼まれて PHP を実行する
FROM php:8.5-fpm
# day16 と同じ。php.ini は置かれていないので、開発用のひな形を使う
RUN cp "$PHP_INI_DIR/php.ini-development" "$PHP_INI_DIR/php.ini"
# day16 と同じ。MySQL につなぐ拡張
RUN docker-php-ext-install pdo_mysql
# ステップ2: プロセスを見る道具（ps）。公式イメージには入っていない
RUN apt-get update && apt-get install -y --no-install-recommends procps && rm -rf /var/lib/apt/lists/*
# ステップ3: FastCGI で PHP-FPM に直接話す道具（cgi-fcgi）。nginx を通さずに 9000番へ頼む
RUN apt-get update && apt-get install -y --no-install-recommends libfcgi-bin && rm -rf /var/lib/apt/lists/*
# ステップ7: 2つめのプール用のユーザー（別アプリを別ユーザーで動かす）
RUN useradd -r -s /usr/sbin/nologin appb
