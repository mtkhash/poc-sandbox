<?php
// day15 の env.cgi と同じことを PHP でやる。PHPは、リクエストを $_SERVER・$_GET・$_POST にあらかじめ分けて渡す
header('Content-Type: text/plain; charset=UTF-8');

echo "PID: ", getmypid(), "\n\n";

echo "== \$_GET（? の後ろ。パーセントエンコーディングは戻してある） ==\n";
var_dump($_GET);

echo "\n== \$_POST（本文。application/x-www-form-urlencoded・multipart/form-data の時だけ） ==\n";
var_dump($_POST);

echo "\n== php://input（本文をそのまま） ==\n";
var_dump(file_get_contents('php://input'));

echo "\n== \$_SERVER ==\n";
ksort($_SERVER);
foreach ($_SERVER as $k => $v) {
    echo $k, '=', is_array($v) ? json_encode($v) : $v, "\n";
}
