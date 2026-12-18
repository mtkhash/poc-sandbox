<?php
// wp eval-file で動かす（day54 ステップ1）。/seed/seed.json の 120 本を公開済みで入れ、IR には PDF を添付する
require_once ABSPATH . 'wp-admin/includes/media.php';
require_once ABSPATH . 'wp-admin/includes/file.php';
require_once ABSPATH . 'wp-admin/includes/image.php';
$cats = [];
foreach (['news' => 'ニュース', 'ir' => 'IR'] as $slug => $name) {
    $t = term_exists($slug, 'category') ?: wp_insert_term($name, 'category', ['slug' => $slug]);
    $cats[$slug] = (int) $t['term_id'];
    if (!get_page_by_path($slug)) wp_insert_post(['post_type' => 'page', 'post_status' => 'publish', 'post_name' => $slug, 'post_title' => $name]);
}
foreach (json_decode(file_get_contents('/seed/seed.json'), true) as $a) {
    $id = wp_insert_post([
        'post_status' => 'publish', 'post_name' => $a['slug'], 'post_title' => $a['title'],
        'post_date' => $a['date'] . ' 10:00:00', 'post_category' => [$cats[$a['category']]],
        'post_content' => implode("\n\n", array_map(fn($p) => "<p>$p</p>", $a['paragraphs'])),
    ], true);
    if (is_wp_error($id)) { WP_CLI::error($id); }
    if (!empty($a['pdf'])) {
        $tmp = wp_tempnam($a['pdf']); copy('/seed/pdf/' . $a['pdf'], $tmp);
        $att = media_handle_sideload(['name' => $a['pdf'], 'tmp_name' => $tmp], $id);
        update_post_meta($id, 'pdf_id', $att);
    }
}
WP_CLI::success('seeded');
