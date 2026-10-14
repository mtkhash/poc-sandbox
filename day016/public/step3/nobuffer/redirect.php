<?php
// lib_trailing.php を読み込んでから、リダイレクトする（投稿の後の303と同じ形）
require __DIR__ . '/../lib_trailing.php';
header('Location: /bbs.php', true, 303);
exit;
