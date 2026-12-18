package pg

// canSeeSQL は「見ている人（$1。ログインしていなければ NULL）が、u の投稿を読めるか」。
// 見える範囲の決まりはここだけに書き、プロフィール・タイムライン・その人の投稿・投稿1つ・いいね・部品・AI の検索で同じものを使う。
// $1 が NULL だと u.id = $1 も EXISTS の中も NULL・false になり、鍵アカウントは見えない。
// この決まりは、1つ1つの投稿ではなく「問い合わせの絞り込み」なので、core には出せず、adapter の SQL にある（偽物では確かめられない）
const canSeeSQL = `(NOT u.is_private OR u.id = $1 OR EXISTS (
	SELECT 1 FROM follows f WHERE f.follower_id = $1 AND f.followee_id = u.id AND f.status = 'accepted'))`

// shownSQL は「その投稿（p）を、見ている人（$1）に出すか」（day67 ステップ3）。載せた後に block と分かって隠した投稿は、
// 書いた本人にだけ出す。canSeeSQL（人の単位）と並べて、投稿を読むどの口にも付ける
const shownSQL = `(p.hidden_at IS NULL OR p.author_id = $1)`
