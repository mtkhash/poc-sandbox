# day63 ステップ3: PHP-FPM に pdo_pgsql を足し、ワーカーを 10 に固定する
FROM php:8.5-fpm
RUN apt-get update && apt-get install -y --no-install-recommends libpq-dev && docker-php-ext-install pdo_pgsql && rm -rf /var/lib/apt/lists/*
RUN printf '[www]\npm = static\npm.max_children = 10\n' > /usr/local/etc/php-fpm.d/zz-day63.conf
COPY index.php /var/www/html/index.php
