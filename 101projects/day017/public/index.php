<?php
// きれいなURLの実験用。/posts/3 のような、実在しないパスでもこのファイルが受ける
header('Content-Type: text/plain; charset=UTF-8');
echo "index.php が受けた REQUEST_URI = " . $_SERVER['REQUEST_URI'] . "\n";
