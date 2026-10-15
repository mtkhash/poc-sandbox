<?php
header('Content-Type: text/plain; charset=UTF-8');
echo "appB who=", trim(shell_exec('id -un') ?? '?'), " pid=", getmypid(),
     " memory_limit=", ini_get('memory_limit'),
     " open_basedir=", ini_get('open_basedir') ?: '(なし)', "\n";
