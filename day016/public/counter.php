<?php
// 問3の実験用: グローバル変数と static 変数は、次のリクエストに残るか
header('Content-Type: text/plain; charset=UTF-8');
$GLOBALS['count'] = ($GLOBALS['count'] ?? 0) + 1;
function hit() { static $n = 0; return ++$n; }
echo "PID ", getmypid(), "  global=", $GLOBALS['count'], "  static=", hit(), "\n";
