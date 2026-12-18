# Apache 2.4（公式イメージ）でCGIを動かす。Perlは公式のalpineのイメージにもともと入っている
FROM httpd:2.4-alpine
# mod_cgid（CGIのスクリプトを、別のデーモンから fork して起動する。マルチスレッドのMPMで使う方）を有効にする。
# ScriptAlias /cgi-bin/ → /usr/local/apache2/cgi-bin/ は、既定の設定に最初から書いてある
RUN sed -i 's|^\s*#LoadModule cgid_module|LoadModule cgid_module|' /usr/local/apache2/conf/httpd.conf
# 掲示板のデータの置き場所。CGIはApacheの実行ユーザー（www-data）で動くので、書けるようにする
RUN mkdir -p /usr/local/apache2/data && chown www-data:www-data /usr/local/apache2/data
# ステップ6: 当時の定番の CGI.pm（Perl 5.22 から標準の配布物に入らなくなった）。比べるために入れる
RUN apk add --no-cache perl-cgi
