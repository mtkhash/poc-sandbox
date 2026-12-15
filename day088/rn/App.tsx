import { StatusBar } from 'expo-status-bar';
import { useCallback, useEffect, useRef, useState } from 'react';
import { ActivityIndicator, FlatList, Pressable, SafeAreaView, StyleSheet, Text, TextInput, View } from 'react-native';
import createClient from 'openapi-fetch';
import type { components, paths } from './src/api/schema';
import { V2, accessToken, login } from './src/auth';
import { hermesHeap, mark } from './src/lab';

type Post = components['schemas']['Post'];

async function client() {
  const token = await accessToken();
  return token ? createClient<paths>({ baseUrl: V2, headers: { Authorization: `Bearer ${token}` } }) : null;
}

// day88 ステップ2: システムのブラウザでログインし、Keychain（expo-secure-store）のトークンで /v2 を呼ぶ
// day88 ステップ3: タイムライン（FlatList、下端で次のページ）と投稿。起動・投稿の時刻を mark で送る
export default function App() {
  const [loggedIn, setLoggedIn] = useState(false);
  const [posts, setPosts] = useState<Post[]>([]);
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [draft, setDraft] = useState('');
  const cursor = useRef<string | null | undefined>(undefined); // undefined = まだ読んでいない、null = 最後まで読んだ
  const loading = useRef(false);
  const firstRowMarked = useRef(false);
  const posted = useRef<{ id: string; started: number } | null>(null);

  const loadMore = useCallback(async () => {
    if (loading.current || cursor.current === null) return;
    loading.current = true;
    try {
      const c = await client();
      if (!c) return;
      const { data, response } = await c.GET('/timeline', { params: { query: { limit: 50, ...(cursor.current ? { cursor: cursor.current } : {}) } } });
      if (!data) { setMessage(`/v2/timeline が失敗（${response.status}）`); return; }
      cursor.current = data.nextCursor;
      setPosts((p) => [...p, ...data.items]);
      if (data.nextCursor === null) mark('end', { ...hermesHeap() });
    } catch (e) {
      setMessage(String(e));
    } finally {
      loading.current = false;
    }
  }, []);

  const start = useCallback(async () => {
    try {
      if (!(await client())) return;
      setLoggedIn(true);
      await loadMore();
    } catch (e) {
      setMessage(String(e));
    }
  }, [loadMore]);

  useEffect(() => { mark('first_screen'); start(); }, [start]);

  const onLogin = async () => {
    setBusy(true);
    try { await login(); await start(); } catch (e) { setMessage(String(e)); } finally { setBusy(false); }
  };

  const send = async () => {
    setBusy(true);
    const started = Date.now();
    try {
      const c = await client();
      if (!c) return;
      const { data, response } = await c.POST('/posts', { body: { body: draft } });
      if (!data) { setMessage(`投稿が失敗（${response.status}）`); return; }
      posted.current = { id: data.id, started };
      setPosts((p) => [data, ...p]);
      setDraft('');
    } catch (e) {
      setMessage(String(e));
    } finally {
      setBusy(false);
    }
  };

  // 行が描かれた（ネイティブの部品の大きさが決まった）時
  const onRowLayout = (p: Post, index: number) => {
    if (!firstRowMarked.current && index === 0) {
      firstRowMarked.current = true;
      mark('first_row', { count: posts.length, ...hermesHeap() });
    }
    if (posted.current && posted.current.id === p.id) {
      mark('post_shown', { ms: Date.now() - posted.current.started });
      posted.current = null;
    }
  };

  return (
    <SafeAreaView style={styles.container}>
      <Text style={styles.title}>SNS（React Native）</Text>
      {loggedIn ? (
        <View style={styles.compose}>
          <TextInput testID="draft" style={styles.input} placeholder="いまどうしてる？" value={draft} onChangeText={setDraft} />
          <Pressable testID="send" disabled={busy || !draft.trim()} onPress={send}><Text style={styles.button}>投稿</Text></Pressable>
        </View>
      ) : (
        <Pressable testID="login" disabled={busy} onPress={onLogin}><Text style={styles.button}>SNS でログイン</Text></Pressable>
      )}
      {message ? <Text style={styles.error} testID="error">{message}</Text> : null}
      <FlatList
        data={posts}
        keyExtractor={(p) => p.id}
        renderItem={({ item, index }) => (
          <View style={styles.row} onLayout={() => onRowLayout(item, index)}>
            <Text style={styles.author}>{item.author.displayName} @{item.author.name}</Text>
            <Text style={styles.body}>{item.body}</Text>
          </View>
        )}
        onEndReached={loadMore}
        onEndReachedThreshold={0.5}
        ListFooterComponent={cursor.current === null ? undefined : <ActivityIndicator />}
      />
      <StatusBar style="auto" />
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, backgroundColor: '#fff' },
  title: { fontSize: 28, fontWeight: 'bold', padding: 16 },
  compose: { flexDirection: 'row', alignItems: 'center', paddingHorizontal: 16 },
  input: { flex: 1, fontSize: 17, paddingVertical: 8 },
  row: { paddingHorizontal: 16, paddingVertical: 10, borderBottomWidth: StyleSheet.hairlineWidth, borderColor: '#ccc' },
  author: { fontSize: 12, color: '#666' },
  body: { fontSize: 17 },
  button: { fontSize: 17, padding: 16, color: '#007aff' },
  error: { fontSize: 15, padding: 16, color: 'red' },
});
