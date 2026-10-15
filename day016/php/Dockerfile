# PHP 8.5 + Apache 2.4（公式イメージ）。PHPは mod_php（Apacheのプロセスの中）で動き、MPMは prefork
FROM php:8.5-apache
# 公式イメージには php.ini がなく、何も置かないとPHPに組み込みの既定値で動く（ステップ1）。
# 開発中は php.ini-development を使う（エラーを画面に出す）。ステップ8で php.ini-production に切り替える
RUN cp "$PHP_INI_DIR/php.ini-development" "$PHP_INI_DIR/php.ini"
# ステップ2: MySQLにつなぐ拡張。PDO（DBの種類によらない共通の書き方）のMySQL用と、
# MySQL専用の mysqli（ステップ8で、当時の書き方の mysqli_real_escape_string を試す）。
# 公式イメージは、拡張をソースからビルドして有効にする docker-php-ext-install を用意している
RUN docker-php-ext-install pdo_mysql mysqli
# ステップ5: APCu（PHPの値を、子プロセスの間で共有するメモリに置く拡張）。リクエストをまたいで何が残るかを比べる
RUN pecl install apcu && docker-php-ext-enable apcu
# ステップ11: mod_rewrite（.htaccess の RewriteRule できれいなURLにする）
RUN a2enmod rewrite
