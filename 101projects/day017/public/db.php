<?php
// DBにつなぐ。掲示板のページが require して使う
function db(): PDO
{
    $dsn = sprintf(
        'mysql:host=%s;dbname=%s;charset=utf8mb4',   // charset: 接続の文字コード（ステップ2。書かないと文字化けしうる）
        getenv('DB_HOST'),
        getenv('DB_NAME'),
    );
    return new PDO($dsn, getenv('DB_USER'), getenv('DB_PASSWORD'), [
        PDO::ATTR_ERRMODE            => PDO::ERRMODE_EXCEPTION, // SQLのエラーで例外を投げる（PHP 8 からの既定。昔は黙って false を返した）
        PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC,       // 行を ['id' => 1, 'name' => …] の形で受け取る
        PDO::ATTR_EMULATE_PREPARES   => false,                  // プリペアドステートメントを、PHPの中でまねせず、MySQLに任せる（ステップ8）
    ]);
}

// HTMLとして解釈されないようにする（day15 の escape_html と同じ役目）
function h(string $s): string
{
    return htmlspecialchars($s, ENT_QUOTES | ENT_SUBSTITUTE | ENT_HTML5, 'UTF-8');
}
