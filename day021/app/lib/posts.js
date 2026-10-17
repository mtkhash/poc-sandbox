import 'server-only';
import { cacheLife, cacheTag } from 'next/cache';
import { supabase } from './supabase';

export const PAGE_SIZE = 20;
// delete_key_hash は anon に GRANT していないので、列を書かない（select('*')）と 42501 で失敗する
const COLUMNS = 'id, name, body, created_at';

// 最新の20件。'use cache' で結果を覚え、投稿・削除の時に cacheTag の 'posts' で捨てる（ステップ2）。
// cacheLife('max') は「時間では作り直さない」。day20 のビルドの代わりに、この関数の結果がページに焼き込まれる
export async function getLatestPosts() {
  'use cache';
  cacheLife('max');
  cacheTag('posts');
  const { data, error } = await supabase.from('posts').select(COLUMNS).order('id', { ascending: false }).limit(PAGE_SIZE);
  if (error) throw new Error(`posts: ${error.message}`);
  return { posts: data, generatedAt: new Date().toISOString() };   // いつ DB を読んだか（day20 の「ビルドした時刻」に当たる）
}
