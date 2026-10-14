<?php
// JavaScriptの中に値を入れる時、h()（HTMLエスケープ）で足りるか
require __DIR__ . '/../db.php';
$name = "'); alert(1); //";   // 利用者が入れた名前のつもり
$js = json_encode($name, JSON_HEX_TAG | JSON_HEX_AMP | JSON_HEX_APOS | JSON_HEX_QUOT | JSON_UNESCAPED_UNICODE);
?>
1. h() だけ:                 <button onclick="greet('<?= h($name) ?>')">あいさつ</button>
2. json_encode だけ:         <button onclick="greet(<?= $js ?>)">あいさつ</button>
3. json_encode してから h(): <button onclick="greet(<?= h($js) ?>)">あいさつ</button>
4. <script> に json_encode:  <script>const name = <?= $js ?>;</script>
