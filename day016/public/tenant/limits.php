<?php
header('Content-Type: text/plain; charset=UTF-8');
foreach (['memory_limit', 'max_execution_time', 'post_max_size'] as $k) echo $k, ' = ', ini_get($k), "\n";
