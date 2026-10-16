# day17 と同じ PHP 8.5 の PHP-FPM（公式イメージ）。Laravel の要る拡張（mbstring・openssl・tokenizer・ctype など）は公式イメージに最初から入っている
FROM php:8.5-fpm
RUN cp "$PHP_INI_DIR/php.ini-development" "$PHP_INI_DIR/php.ini"
# MySQL につなぐ拡張（day16/17 と同じ）
RUN docker-php-ext-install pdo_mysql
