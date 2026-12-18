// Supabase（PostgreSQL + RLS）のログインと読み書き。backend-firebase.js と同じ形の関数を出す。
// supabase-js はビルドなしで使うため、CDNのESMを版を固定して読む。
import { createClient } from "https://cdn.jsdelivr.net/npm/@supabase/supabase-js@2.117.3/+esm";
import { SUPABASE_URL, SUPABASE_PUBLISHABLE_KEY } from "./config.js";

export const name = "Supabase";

// flowType: "pkce" で、ログイン後のリダイレクトにトークンではなく一度きりのコード（?code=）を載せる。
// 既定の implicit だと、アクセストークンがURLのフラグメント（#access_token=）に載って戻ってくる。
const supabase = createClient(SUPABASE_URL, SUPABASE_PUBLISHABLE_KEY, {
  auth: { flowType: "pkce" },
});

let currentUserId = null;

// ログイン・ログアウトのたびに callback({ id, label } | null) を呼ぶ。
// 最初の1回（INITIAL_SESSION）で、PKCEの ?code= をセッションに交換した結果も届く。
// コールバックの中で supabase の他の関数を await すると詰まることがあるので、setTimeout で外に出す。
export function onUserChange(callback) {
  supabase.auth.onAuthStateChange((event, session) => {
    const user = session?.user ?? null;
    const changed = currentUserId !== (user?.id ?? null);
    currentUserId = user?.id ?? null;
    if (event === "INITIAL_SESSION" || changed) {
      const label = user ? (user.user_metadata?.user_name ?? user.email ?? user.id) : null;
      setTimeout(() => callback(user ? { id: user.id, label } : null), 0);
    }
  });
}

export async function login() {
  const { error } = await supabase.auth.signInWithOAuth({
    provider: "github",
    // 戻る先。SupabaseのURL Configuration（Site URL / Redirect URLs）に入っていないと、Site URLに戻される。
    options: { redirectTo: location.origin + location.pathname + location.search },
  });
  if (error) throw error;
}

export async function logout() {
  await supabase.auth.signOut();
}

// 自分の行だけが返る（クエリは全件で、絞っているのはRLS）。
export async function loadDays() {
  const { data, error } = await supabase.from("days").select("day, title, status, notes").order("day");
  if (error) throw error;
  return data;
}

// user_id は送らず、DBの既定値（auth.uid()）に任せる。
// (user_id, day) が既にあれば更新（upsert）なので、INSERT と UPDATE の両方のポリシーが要る。
export async function saveDays(entries) {
  const rows = entries.map(({ day, title, status, notes }) => ({ day, title, status, notes }));
  const { error } = await supabase.from("days").upsert(rows, { onConflict: "user_id,day" });
  if (error) throw error;
}
