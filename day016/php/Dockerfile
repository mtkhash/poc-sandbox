# PHP 8.5 + Apache 2.4（公式イメージ）。PHPは mod_php（Apacheのプロセスの中）で動き、MPMは prefork
FROM php:8.5-apache
# 公式イメージには php.ini がなく、何も置かないとPHPに組み込みの既定値で動く（ステップ1）。
# 開発中は php.ini-development を使う（エラーを画面に出す）。ステップ8で php.ini-production に切り替える
RUN cp "$PHP_INI_DIR/php.ini-development" "$PHP_INI_DIR/php.ini"
