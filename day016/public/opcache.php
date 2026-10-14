<?php
// OPcacheが効いているか（PHP 8.5 から OPcache は常に組み込み）
header('Content-Type: text/plain; charset=UTF-8');
$s = opcache_get_status(false);
echo "PID ", getmypid(), "\n";
echo "opcache_enabled: ", var_export($s['opcache_enabled'], true), "\n";
echo "cached scripts: ", $s['opcache_statistics']['num_cached_scripts'], "\n";
echo "hits: ", $s['opcache_statistics']['hits'], "  misses: ", $s['opcache_statistics']['misses'], "\n";
echo "error_reporting(): ", error_reporting(), " (E_ALL=", E_ALL, ")\n";
