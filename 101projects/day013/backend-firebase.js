// Firebase（Firestore + Security Rules）のログインと読み書き。backend-supabase.js と同じ形の関数を出す。
// Firebase JS SDK はビルドなしで使うため、gstatic のESMを版を固定して読む。
import { initializeApp } from "https://www.gstatic.com/firebasejs/13.0.0/firebase-app.js";
import {
  getAuth,
  GithubAuthProvider,
  onAuthStateChanged,
  signInWithPopup,
  signOut,
} from "https://www.gstatic.com/firebasejs/13.0.0/firebase-auth.js";
import {
  collection,
  doc,
  getDocs,
  getFirestore,
  serverTimestamp,
  writeBatch,
} from "https://www.gstatic.com/firebasejs/13.0.0/firebase-firestore.js";
import { FIREBASE_CONFIG } from "./config.js";

export const name = "Firebase";

const app = initializeApp(FIREBASE_CONFIG);
const auth = getAuth(app);
const db = getFirestore(app);

// データは users/{uid}/days/{day} のドキュメント。テーブルの1行に当たるのがドキュメント1つで、
// SupabaseのRLSの user_id 列の代わりに、パス（どのユーザーの下か）で持ち主を表す。
function daysCollection() {
  return collection(db, "users", auth.currentUser.uid, "days");
}

// ログイン・ログアウトのたびに callback({ id, label } | null) を呼ぶ。最初の1回は、保存されたセッションを読んだ後。
export function onUserChange(callback) {
  onAuthStateChanged(auth, (user) => {
    const label = user ? (user.displayName ?? user.email ?? user.uid) : null;
    callback(user ? { id: user.uid, label } : null);
  });
}

// リダイレクトではなくポップアップでログインする。リダイレクト方式は、authDomain（firebaseapp.com）と
// アプリのドメイン（localhost）が違うと、ブラウザのサードパーティのストレージの制限で失敗することがある。
export async function login() {
  await signInWithPopup(auth, new GithubAuthProvider());
}

export async function logout() {
  await signOut(auth);
}

// 自分のコレクションを全部読む。Supabaseと違い、他人の分まで「全件」を頼むクエリは書けない
// （ルールで拒否される。ルールはフィルターではなく、クエリ全体を通すか拒否するかを決める）。
export async function loadDays() {
  const snapshot = await getDocs(daysCollection());
  return snapshot.docs.map((d) => ({ day: Number(d.id), ...d.data() }));
}

// 複数のドキュメントをまとめて書く（バッチは1回に500件まで）。updatedAt はサーバーの時刻にする
// （Supabaseのトリガーの代わり。ルールで request.time と一致することを確かめる）。
export async function saveDays(entries) {
  const batch = writeBatch(db);
  for (const { day, title, status, notes } of entries) {
    batch.set(doc(daysCollection(), String(day)), { title, status, notes, updatedAt: serverTimestamp() });
  }
  await batch.commit();
}
