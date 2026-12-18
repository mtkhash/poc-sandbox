<?php
// /news/・/ir/ は固定ページ。スラッグと同じカテゴリーの記事を全部並べる。/contact/ はフォーム（ステップ6）
$slug = get_post_field('post_name');
corp_head(get_the_title()); ?>
<h1><?= esc_html(get_the_title()) ?></h1>
<?php if ($slug === 'contact') { corp_contact_form(); } else { corp_list($slug, -1); } corp_foot();
