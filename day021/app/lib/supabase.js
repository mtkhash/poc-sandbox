import 'server-only';   // ブラウザ向けのコードから import すると、ビルドがエラーで止まる
import { createClient } from '@supabase/supabase-js';

// サーバー（Next.js）からだけ使う。NEXT_PUBLIC_ を付けない環境変数は、ブラウザに配る JS に入らない。
// publishable キーなので、DB では anon ロール（GRANT と RLS で許した分だけ）として動く
const options = { auth: { persistSession: false } };   // ログインは使わない
export const supabase = createClient(process.env.SUPABASE_URL, process.env.SUPABASE_PUBLISHABLE_KEY, options);

// 書く時だけ使う。secret キーは DB では service_role になる。DB の側で、投稿・削除の2つの関数を呼ぶことだけを許してある
export const supabaseWriter = createClient(process.env.SUPABASE_URL, process.env.SUPABASE_SECRET_KEY, options);
