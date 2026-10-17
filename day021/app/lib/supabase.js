import 'server-only';   // ブラウザ向けのコードから import すると、ビルドがエラーで止まる
import { createClient } from '@supabase/supabase-js';

// サーバー（Next.js）からだけ使う。NEXT_PUBLIC_ を付けない環境変数は、ブラウザに配る JS に入らない。
// publishable キーなので、DB では anon ロール（GRANT と RLS で許した分だけ）として動く
export const supabase = createClient(process.env.SUPABASE_URL, process.env.SUPABASE_PUBLISHABLE_KEY, {
  auth: { persistSession: false },   // ログインは使わない
});
