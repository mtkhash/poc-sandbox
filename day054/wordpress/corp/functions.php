<?php
// day54 ステップ1: ほかの構成と同じ見た目にするための最小のテーマ。
// IR の PDF は投稿のメタ pdf_id（添付の ID）に持ち、画面と REST（ヘッドレスの D 用）の両方に URL を出す
add_action('init', function () {
    register_post_meta('post', 'pdf_id', ['type' => 'integer', 'single' => true, 'show_in_rest' => false]);
});
add_action('rest_api_init', function () {
    register_rest_field('post', 'pdf_url', ['get_callback' => fn($p) => corp_pdf_url($p['id'])]);
});
function corp_pdf_url($post_id) {
    $id = (int) get_post_meta($post_id, 'pdf_id', true);
    return $id ? wp_get_attachment_url($id) : null;
}
function corp_head($title) { ?>
<!doctype html><html lang="ja"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title><?= esc_html($title) ?> | Example Holdings</title><link rel="stylesheet" href="/wp-content/themes/corp/site.css"></head>
<body><header><a href="/" class="logo">Example Holdings</a><nav><a href="/news/">ニュース</a><a href="/ir/">IR</a><a href="/contact/">お問い合わせ</a></nav></header><main>
<?php }
function corp_foot() { ?>
</main><footer>© Example Holdings（架空の会社）</footer></body></html>
<?php }
function corp_list($category, $n) {
    $q = new WP_Query(['category_name' => $category, 'posts_per_page' => $n, 'no_found_rows' => true]);
    echo '<ul class="list">';
    foreach ($q->posts as $p) {
        printf('<li><time>%s</time> <a href="%s">%s</a></li>', esc_html(get_the_date('Y-m-d', $p)), esc_url(get_permalink($p)), esc_html(get_the_title($p)));
    }
    echo '</ul>';
}
