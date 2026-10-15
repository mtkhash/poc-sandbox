# PHP 8.5 の PHP-FPM（公式イメージ）。Webサーバーは入っていない。nginx から FastCGI（9000番）で頼まれて PHP を実行する
FROM php:8.5-fpm
# day16 と同じ。php.ini は置かれていないので、開発用のひな形を使う
RUN cp "$PHP_INI_DIR/php.ini-development" "$PHP_INI_DIR/php.ini"
# day16 と同じ。MySQL につなぐ拡張
RUN docker-php-ext-install pdo_mysql
