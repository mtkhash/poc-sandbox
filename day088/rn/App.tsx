import { StatusBar } from 'expo-status-bar';
import { useCallback, useEffect, useState } from 'react';
import { Pressable, SafeAreaView, StyleSheet, Text } from 'react-native';
import createClient from 'openapi-fetch';
import type { paths } from './src/api/schema';
import { V2, accessToken, login, logout } from './src/auth';

// day88 ステップ2: システムのブラウザでログインし、Keychain（expo-secure-store）のトークンで /v2/me を呼ぶ
export default function App() {
  const [name, setName] = useState<string | null>(null);
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);

  const loadMe = useCallback(async () => {
    const token = await accessToken();
    if (!token) return;
    const client = createClient<paths>({ baseUrl: V2, headers: { Authorization: `Bearer ${token}` } });
    const { data, response } = await client.GET('/me');
    if (data) { setName(data.name); setMessage(''); } else setMessage(`/v2/me が失敗（${response.status}）`);
  }, []);

  useEffect(() => { loadMe(); }, [loadMe]);

  const onLogin = async () => {
    setBusy(true);
    try { await login(); await loadMe(); } catch (e) { setMessage(String(e)); } finally { setBusy(false); }
  };

  return (
    <SafeAreaView style={styles.container}>
      <Text style={styles.title}>SNS（React Native）</Text>
      {name ? (
        <>
          <Text style={styles.row} testID="me-name">ログイン中: {name}</Text>
          <Pressable onPress={async () => { await logout(); setName(null); }}><Text style={styles.button}>ログアウト</Text></Pressable>
        </>
      ) : (
        <Pressable testID="login" disabled={busy} onPress={onLogin}><Text style={styles.button}>SNS でログイン</Text></Pressable>
      )}
      {message ? <Text style={styles.error} testID="error">{message}</Text> : null}
      <StatusBar style="auto" />
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, backgroundColor: '#fff' },
  title: { fontSize: 28, fontWeight: 'bold', padding: 16 },
  row: { fontSize: 17, padding: 16 },
  button: { fontSize: 17, padding: 16, color: '#007aff' },
  error: { fontSize: 15, padding: 16, color: 'red' },
});
