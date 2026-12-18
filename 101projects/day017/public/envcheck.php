<?php
// 環境変数が getenv() と $_SERVER のどちらから見えるか（ステップ1）
header('Content-Type: text/plain; charset=UTF-8');
foreach (['DB_HOST', 'DB_PASSWORD', 'HOSTNAME', 'PATH'] as $k) {
    printf("%-12s getenv=%-10s \$_SERVER=%s\n", $k, var_export(getenv($k), true), var_export($_SERVER[$k] ?? null, true));
}
