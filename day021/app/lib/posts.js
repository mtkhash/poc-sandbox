import 'server-only';
import { cacheLife, cacheTag } from 'next/cache';
import { supabase } from './supabase';

export const PAGE_SIZE = 20;
// delete_key_hash は anon に GRANT していないので、列を書かない（select('*')）と 42501 で失敗する
const COLUMNS = 'id, name, body, created_at';

// before を渡すと「その id より古い」20件（day17・19 と同じキーセットページング）。渡さなければ最新の20件。
// 'use cache' は引数ごとに別の作り置きになる。cacheLife('max') は「時間では作り直さない」。
// 名札（cacheTag）: 最新のページには 'posts:latest'、どのページにも載っている投稿ごとの 'post:<id>'。
// 投稿の時は 'posts:latest' だけ、削除の時は 'post:<id>' だけを捨てる（app/actions.js）。
// キーセットなので、新しい投稿があっても古いページの中身はずれない（day20 は番号で切ったので全ページが変わった）
export async function getPosts(before = null) {
  'use cache';
  cacheLife('max');
  let query = supabase.from('posts').select(COLUMNS).order('id', { ascending: false }).limit(PAGE_SIZE + 1);   // 1件多く読み、次のページがあるかを知る
  if (before !== null) query = query.lt('id', before);
  const { data, error } = await query;
  if (error) throw new Error(`posts: ${error.message}`);
  const posts = data.slice(0, PAGE_SIZE);
  // 'posts' は全ページに付ける（DB から「たくさん変わった」と知らされた時に、まとめて捨てる用。app/api/revalidate）
  cacheTag('posts', ...(before === null ? ['posts:latest'] : []), ...posts.map((p) => `post:${p.id}`));
  return {
    posts,
    next: data.length > PAGE_SIZE ? posts.at(-1).id : null,
    generatedAt: new Date().toISOString(),   // いつ DB を読んだか（day20 の「ビルドした時刻」に当たる）
  };
}
