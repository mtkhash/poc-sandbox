<?php
// day54 ステップ2: 記事が公開・取り下げ・公開中に更新された時に、D（ヘッドレス）の作り置きを捨てさせる。
// WordPress には公開を外へ知らせる Webhook が標準でないので、状態の変わり目のフックで自分で送る。
// mu-plugins（must-use）は管理画面から止められず、テーマを変えても動く
function day54_revalidate() {
    // blocking: false は送ったら返事を待たない（公開ボタンを押した人を待たせない）。届いたかは分からない
    $res = wp_remote_post('http://next-wp:3000/api/revalidate/', [
        'headers' => ['x-revalidate-secret' => 'local-revalidate-secret'],
        'timeout' => 2,
        'blocking' => getenv('DAY54_HOOK_BLOCKING') === '1',
    ]);
    if (is_wp_error($res)) error_log('day54 revalidate: ' . $res->get_error_message());
}
add_action('transition_post_status', function ($new, $old, $post) {
    if ($post->post_type === 'post' && ($new === 'publish' || $old === 'publish')) day54_revalidate();
}, 10, 3);
// ゴミ箱を通らずに消す（REST の force=true・wp post delete --force）と、状態の変わり目のフックは呼ばれない。
// これを足すまで、消した記事が D のトップに残り続けた
add_action('deleted_post', function ($id, $post) {
    if ($post->post_type === 'post' && $post->post_status === 'publish') day54_revalidate();
}, 10, 2);
