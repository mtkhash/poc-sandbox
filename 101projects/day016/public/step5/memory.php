<?php
// ステップ5: この子プロセスのメモリのうち、親や兄弟と共有している分と、自分だけの分
header('Content-Type: text/plain; charset=UTF-8');
$m = [];
foreach (file('/proc/self/smaps_rollup') as $line) {
    if (preg_match('/^(\w+):\s+(\d+) kB/', $line, $x)) {
        $m[$x[1]] = (int) $x[2];
    }
}
printf("PID %d | Rss %5d kB = 共有 %5d kB（Shared_Clean %d + Shared_Dirty %d）+ 自分だけ %5d kB | Pss %5d kB\n",
    getmypid(), $m['Rss'], $m['Shared_Clean'] + $m['Shared_Dirty'], $m['Shared_Clean'], $m['Shared_Dirty'],
    $m['Private_Clean'] + $m['Private_Dirty'], $m['Pss']);
