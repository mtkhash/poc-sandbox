// Supabase のログインと読み書き。day13 の backend-supabase.js を TypeScript にした。
// 手元ではメールとパスワードでログインする（GitHub のログインは、手元の Supabase 用の OAuth App の登録が要るので使わない）
import { createClient } from "@supabase/supabase-js";

import type { Day } from "./tracker";

// VITE_ で始まる値だけがブラウザ向けの JS に埋め込まれる（day21 の NEXT_PUBLIC_ と同じ）。publishable キーは配ってよい値
const supabase = createClient(import.meta.env.VITE_SUPABASE_URL, import.meta.env.VITE_SUPABASE_PUBLISHABLE_KEY, {
  auth: { flowType: "pkce" },
});

export type User = { id: string; label: string };

// ログイン・ログアウトのたびに callback を呼ぶ。外す関数を返す（React の useEffect の後片付けで使う）
export function onUserChange(callback: (user: User | null) => void): () => void {
  let current: string | null | undefined;
  const { data } = supabase.auth.onAuthStateChange((event, session) => {
    const u = session?.user ?? null;
    if (event === "INITIAL_SESSION" || current !== (u?.id ?? null)) {
      current = u?.id ?? null;
      // コールバックの中で supabase の他の関数を await すると詰まることがあるので、外に出す（day13 と同じ）
      setTimeout(() => callback(u ? { id: u.id, label: u.email ?? u.id } : null), 0);
    }
  });
  return () => data.subscription.unsubscribe();
}

export async function login(email: string, password: string) {
  const { error } = await supabase.auth.signInWithPassword({ email, password });
  if (error) throw error;
}

export async function logout() {
  await supabase.auth.signOut();
}

// 自分の行だけが返る（クエリは全件で、絞っているのは RLS。day13 と同じ）
export async function loadDays(): Promise<Day[]> {
  const { data, error } = await supabase.from("days").select("day, title, status, notes").order("day");
  if (error) throw error;
  return data as Day[];
}

// user_id は送らず、DB の既定値（auth.uid()）に任せる
export async function saveDays(entries: Day[]) {
  const rows = entries.map(({ day, title, status, notes }) => ({ day, title, status, notes }));
  const { error } = await supabase.from("days").upsert(rows, { onConflict: "user_id,day" });
  if (error) throw error;
}
