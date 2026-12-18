import 'server-only';   // ブラウザ向けのコードから import すると、ビルドがエラーで止まる
import { createClient } from '@supabase/supabase-js';

// サーバー（Next.js）からだけ使う。NEXT_PUBLIC_ を付けない環境変数は、ブラウザに配る JS に入らない。
// publishable キーなので、DB では anon ロール（GRANT と RLS で許した分だけ）として動く
const options = {
  auth: { persistSession: false },   // ログインは使わない
  // supabase-js は中で fetch を使い、Next.js はその応答を .next/cache/fetch-cache に15分覚える。
  // 作り置きは 'use cache' で管理するので、ここは毎回 DB に聞く。書かないと、DB を作り直した後のビルドが
  // 13分前の応答（もう DB にない投稿）でページを作り、DB が止まっていてもビルドが通った（ステップ1・3）
  global: { fetch: (url, init) => fetch(url, { ...init, cache: 'no-store' }) },
};
export const supabase = createClient(process.env.SUPABASE_URL, process.env.SUPABASE_PUBLISHABLE_KEY, options);

// 書く時だけ使う。secret キーは DB では service_role になる。DB の側で、投稿・削除の2つの関数を呼ぶことだけを許してある
export const supabaseWriter = createClient(process.env.SUPABASE_URL, process.env.SUPABASE_SECRET_KEY, options);
