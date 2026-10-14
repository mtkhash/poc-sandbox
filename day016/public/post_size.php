<?php
// 問2の実験用: 大きな本文を送った時に、PHPが何を渡してくるか
header('Content-Type: text/plain; charset=UTF-8');
echo "CONTENT_LENGTH: ", $_SERVER['CONTENT_LENGTH'] ?? '(なし)', "\n";
echo "post_max_size: ", ini_get('post_max_size'), "\n";
echo "count(\$_POST): ", count($_POST), "\n";
echo "strlen(php://input): ", strlen(file_get_contents('php://input')), "\n";
echo "error_get_last: ", json_encode(error_get_last(), JSON_UNESCAPED_UNICODE), "\n";
