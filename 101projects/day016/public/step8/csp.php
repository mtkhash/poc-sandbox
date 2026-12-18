<?php
// ステップ8-2: CSP（最後の守り）。エスケープを1か所わざと外し、CSPの有無で動くか見る
// ?csp=1 なら Content-Security-Policy を付ける
if (isset($_GET['csp'])) {
    header("Content-Security-Policy: default-src 'self'; script-src 'self'");  // インラインのスクリプトを許さない
}
$name = $_GET['name'] ?? '<img src=x onerror="document.title=\'XSS\'">';
?>
<!DOCTYPE html><html lang="ja"><meta charset="UTF-8"><body>
<p><?= $name ?></p>   <!-- エスケープを外している（わざと） -->
</body></html>
