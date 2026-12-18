<?php
// day54 ステップ6: 問い合わせ。/contact/ のフォーム（テーマの page.php）を admin-post.php で受け、
// 会社あて（info@corp.test）と、送った人への自動返信の2通を wp_mail で送る。保存はしない（メールだけ）。
// 既定の wp_mail は送り主が wordpress@localhost で、PHPMailer が「不正な送り主」と断り false を返した（コンテナに sendmail もない）

// 送り主は wp_mail_from で変える。phpmailer_init の中で setFrom しても、その前に wp_mail が既定の
// wordpress@localhost を設定して失敗し、フックまで来なかった
add_filter('wp_mail_from', fn($default) => getenv('DAY54_MAIL_FROM') ?: $default);
add_filter('wp_mail_from_name', fn($default) => getenv('DAY54_MAIL_FROM') ? 'Example Holdings' : $default);

// メールは手元の Mailpit（SMTP）へ。DKIM は環境変数で切り替える（比べるため）
add_action('phpmailer_init', function ($m) {
    $m->isSMTP();
    $m->Host = 'mailpit';
    $m->Port = 1025;
    $m->SMTPAuth = false;
    $m->SMTPAutoTLS = false;
    // 封筒の送り主（Return-Path。SPF が見る）。既定は From と揃える。DAY54_MAIL_SENDER で別にできる（比べるため）
    $m->Sender = getenv('DAY54_MAIL_SENDER') ?: $m->From;
    if (getenv('DAY54_DKIM') === '1') {
        $m->DKIM_domain = 'corp.test';
        $m->DKIM_selector = 'd54';
        $m->DKIM_private = '/out/dkim.pem';
        // i=（署名した人）は d= の中でないと署名が無効になる。From が他のドメインの時は付けない
        if (str_ends_with($m->From, '@corp.test')) $m->DKIM_identity = $m->From;
    }
});

// 迷惑な送信の対策（DAY54_SPAM_GUARD=1 の時だけ）。フォームに埋める時刻と署名
function day54_form_token() {
    $ts = time();
    return [$ts, hash_hmac('sha256', (string) $ts, wp_salt('nonce'))];
}
function day54_guard_reason() {
    if (getenv('DAY54_SPAM_GUARD') !== '1') return null;
    if (($_POST['website'] ?? '') !== '') return 'honeypot';   // 人には見えない欄。埋めたらボット
    $ts = (int) ($_POST['ts'] ?? 0);
    if (!hash_equals(hash_hmac('sha256', (string) $ts, wp_salt('nonce')), (string) ($_POST['sig'] ?? ''))) return 'token';
    $age = time() - $ts;
    if ($age < 3) return 'too-fast';        // 開いてから 3 秒より早い
    if ($age > 3600) return 'expired';
    // 同じ IP から 10 分に 5 回まで（transient に数を持つ）
    $key = 'day54_rl_' . md5($_SERVER['REMOTE_ADDR'] ?? '');
    $n = (int) get_transient($key);
    if ($n >= 5) return 'rate-limit';
    set_transient($key, $n + 1, 600);
    return null;
}

function day54_contact() {
    $back = home_url('/contact/');
    if ($why = day54_guard_reason()) { wp_safe_redirect(add_query_arg('error', $why, $back), 303); exit; }
    $name = sanitize_text_field($_POST['name'] ?? '');
    $email = sanitize_email($_POST['email'] ?? '');
    $body = sanitize_textarea_field($_POST['message'] ?? '');
    if ($name === '' || !is_email($email) || $body === '' || mb_strlen($body) > 2000) { wp_safe_redirect(add_query_arg('error', 'invalid', $back), 303); exit; }
    $ok1 = wp_mail('info@corp.test', "問い合わせ: $name", "名前: $name\nメール: $email\n\n$body", ["Reply-To: $email"]);
    $ok2 = wp_mail($email, 'お問い合わせを受け付けました', "$name 様\n\nお問い合わせを受け付けました。\n\nExample Holdings");
    wp_safe_redirect(add_query_arg($ok1 && $ok2 ? ['sent' => '1'] : ['error' => 'mail'], $back), 303);
    exit;
}
add_action('admin_post_nopriv_day54_contact', 'day54_contact');
add_action('admin_post_day54_contact', 'day54_contact');
