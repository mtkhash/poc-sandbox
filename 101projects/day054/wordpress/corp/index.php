<?php the_post(); corp_head(get_the_title()); ?>
<article><h1><?= esc_html(get_the_title()) ?></h1><time><?= esc_html(get_the_date('Y-m-d')) ?></time>
<?php the_content(); ?>
<?php if ($u = corp_pdf_url(get_the_ID())) printf('<p><a href="%s">PDF</a></p>', esc_url($u)); ?>
</article>
<?php corp_foot();
