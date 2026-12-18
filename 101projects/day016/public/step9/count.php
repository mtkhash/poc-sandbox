<?php
header('Content-Type: text/plain; charset=UTF-8');
echo "受け取ったファイルの数: ", count($_FILES['f'] ?? []), "\n";
echo "POSTの項目の数: ", count($_POST), "\n";
