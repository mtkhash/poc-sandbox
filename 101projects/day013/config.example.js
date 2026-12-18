// 見本。config.js にコピーして値を入れる（config.js はgitの対象外）。
// どれもブラウザに配る値で秘密ではないが、知っていれば誰でもAPIを叩けるのでリポジトリには置かない。
// 守りはキーではなく、DBの側（SupabaseのGRANTとRLS / FirestoreのSecurity Rules）にある。
export const SUPABASE_URL = "https://<project-ref>.supabase.co";
export const SUPABASE_PUBLISHABLE_KEY = "sb_publishable_...";

// Firebaseコンソールの「プロジェクトの設定」→「マイアプリ」の firebaseConfig
export const FIREBASE_CONFIG = {
  apiKey: "...",
  authDomain: "<project-id>.firebaseapp.com",
  projectId: "<project-id>",
  storageBucket: "<project-id>.firebasestorage.app",
  messagingSenderId: "...",
  appId: "...",
};
