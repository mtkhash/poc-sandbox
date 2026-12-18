// day88 ステップ2: SNS の認可サーバー（day68）に、ネイティブアプリとしてログインする（RFC 8252）。SwiftUI の Auth.swift と同じ流れ
import AsyncStorage from '@react-native-async-storage/async-storage';
import * as Crypto from 'expo-crypto';
import * as SecureStore from 'expo-secure-store';
import * as WebBrowser from 'expo-web-browser';

export const ISSUER = 'http://localhost:8100';
export const V2 = 'http://localhost:8101/v2';
const RESOURCE = 'http://localhost:8101/v2';
const REDIRECT = 'dev.example.snsrn:/callback';

const b64url = (b64: string) => b64.replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
const randomB64url = () => {
  const bytes = Crypto.getRandomBytes(32);
  return b64url(btoa(String.fromCharCode(...bytes)));
};

// client_id は秘密ではない（公開クライアント）ので AsyncStorage でよい
async function clientID(): Promise<string> {
  const saved = await AsyncStorage.getItem('sns.client_id');
  if (saved) return saved;
  const res = await fetch(`${ISSUER}/oauth/register`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      client_name: 'SNS（React Native）', redirect_uris: [REDIRECT], application_type: 'native',
      grant_types: ['authorization_code', 'refresh_token'], token_endpoint_auth_method: 'none',
    }),
  });
  if (res.status !== 201) throw new Error(`登録できません: ${await res.text()}`);
  const id = (await res.json()).client_id as string;
  await AsyncStorage.setItem('sns.client_id', id);
  return id;
}

async function token(form: Record<string, string>) {
  // SNS は Content-Type を完全一致で見るので、URLSearchParams に任せず（;charset=UTF-8 が付く）文字列で送る
  const res = await fetch(`${ISSUER}/oauth/token`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams(form).toString(),
  });
  if (res.status !== 200) throw new Error(`トークン: ${await res.text()}`);
  return (await res.json()) as { access_token: string; refresh_token?: string; expires_in: number };
}

export async function login(ephemeral = false): Promise<void> {
  const id = await clientID();
  const verifier = randomB64url();
  const state = randomB64url();
  const challenge = b64url(await Crypto.digestStringAsync(Crypto.CryptoDigestAlgorithm.SHA256, verifier, { encoding: Crypto.CryptoEncoding.BASE64 }));
  const q = new URLSearchParams({
    response_type: 'code', client_id: id, redirect_uri: REDIRECT, code_challenge: challenge, code_challenge_method: 'S256',
    state, scope: 'read write', resource: RESOURCE,
  });
  // iOS では ASWebAuthenticationSession。preferEphemeralSession: false で Safari と Cookie を共有する
  const r = await WebBrowser.openAuthSessionAsync(`${ISSUER}/oauth/authorize?${q}`, REDIRECT, { preferEphemeralSession: ephemeral });
  if (r.type !== 'success') throw new Error(`ログインが終わりませんでした: ${r.type}`);
  const cb = new URL(r.url);
  if (cb.searchParams.get('error')) throw new Error(`拒否: ${cb.searchParams.get('error')}`);
  if (cb.searchParams.get('state') !== state) throw new Error('state が違います');
  const iss = cb.searchParams.get('iss');
  if (iss && iss !== ISSUER) throw new Error(`iss が違います: ${iss}`);
  const code = cb.searchParams.get('code');
  if (!code) throw new Error('code がありません');
  const t = await token({ grant_type: 'authorization_code', code, code_verifier: verifier, redirect_uri: REDIRECT, client_id: id, resource: RESOURCE });
  await save(t);
}

async function save(t: { access_token: string; refresh_token?: string; expires_in: number }) {
  await SecureStore.setItemAsync('sns.access', t.access_token);
  await AsyncStorage.setItem('sns.access_exp', String(Date.now() + t.expires_in * 1000));
  if (t.refresh_token) {
    // 比べる実験（day88 ステップ2）: 同じ refresh トークンを、ただのファイル（AsyncStorage）と Keychain（expo-secure-store）の両方に置く。
    // 本物のアプリでは SecureStore だけにする
    await AsyncStorage.setItem('sns.refresh.async', t.refresh_token);
    await SecureStore.setItemAsync('sns.refresh.secure', t.refresh_token);
  }
}

// day88 ステップ3: 保存したトークンを使い回し、期限の 30 秒前を過ぎていたら refresh で取り直す（SwiftUI の Session.validAccess と同じ）。
// refresh は使うたびに替わるので、新しい方を保存し直す
// refresh は 1 本だけ飛ばす（single-flight）。起動の直後に、一覧の読み込みと FlatList の onEndReached が同時に期限切れを見て
// 同じ refresh を 2 回送ると、SNS は 2 回目を使い回しと見て系列ごと止め、ログアウトされた（day88 ステップ3）
let inflight: Promise<string | null> | null = null;
export function accessToken(): Promise<string | null> {
  inflight ??= fresh().finally(() => { inflight = null; });
  return inflight;
}

async function fresh(): Promise<string | null> {
  const [a, exp] = await Promise.all([SecureStore.getItemAsync('sns.access'), AsyncStorage.getItem('sns.access_exp')]);
  if (a && Number(exp ?? 0) - 30_000 > Date.now()) return a;
  const [r, id] = await Promise.all([SecureStore.getItemAsync('sns.refresh.secure'), AsyncStorage.getItem('sns.client_id')]);
  if (!r || !id) return null;
  const t = await token({ grant_type: 'refresh_token', refresh_token: r, client_id: id, resource: RESOURCE });
  await save(t);
  return t.access_token;
}

export async function logout() {
  await SecureStore.deleteItemAsync('sns.access');
  await SecureStore.deleteItemAsync('sns.refresh.secure');
  await AsyncStorage.removeItem('sns.refresh.async');
}

// day88 ステップ4: 圏外で refresh できない時も、refresh を持っていればログイン中として前回の内容を出す
export async function hasRefresh(): Promise<boolean> {
  return (await SecureStore.getItemAsync('sns.refresh.secure')) !== null;
}
