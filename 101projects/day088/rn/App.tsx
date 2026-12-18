import { StatusBar } from 'expo-status-bar';
import { useCallback, useEffect, useRef, useState } from 'react';
import { ActivityIndicator, FlatList, Pressable, SafeAreaView, StyleSheet, Text, TextInput, View } from 'react-native';
import AsyncStorage from '@react-native-async-storage/async-storage';
import { File, Paths } from 'expo-file-system';
import createClient from 'openapi-fetch';
import type { components, paths } from './src/api/schema';
import { V2, accessToken, hasRefresh, login, logout } from './src/auth';
import { hermesHeap, mark } from './src/lab';
import { OTA_LABEL, markOta } from './src/ota';
import { onOpen, requestAndRegister } from './src/push';

type Post = components['schemas']['Post'];

async function client() {
  const token = await accessToken();
  return token ? createClient<paths>({ baseUrl: V2, headers: { Authorization: `Bearer ${token}` } }) : null;
}

// day88 ステップ2: システムのブラウザでログインし、Keychain（expo-secure-store）のトークンで /v2 を呼ぶ
// day88 ステップ3: タイムライン（FlatList、下端で次のページ）と投稿。起動・投稿の時刻を mark で送る
// day88 ステップ4: 下書き（sns.draft）と先頭の行（sns.topId）を AsyncStorage に書き、起動の時に読んで戻す（RN に OS の状態の復元の口はない）。
// タイムラインの最初のページを Caches の timeline.json に写し、通信が失敗したら「圏外: 前回の内容」として出す。ログアウトで全部消す
const cacheFile = () => new File(Paths.cache, 'timeline.json');

async function showCache(): Promise<Post[] | null> {
  try {
    const f = cacheFile();
    if (!f.exists) return null;
    return JSON.parse(await f.text()) as Post[];
  } catch {
    return null;
  }
}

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
  const list = useRef<FlatList<Post>>(null);
  const restoring = useRef(true); // 戻すまでは、最初に描いた行で sns.topId を上書きしない
  const postsRef = useRef<Post[]>([]);
  postsRef.current = posts;
  // day88 ステップ6: 押した通知の postId。読み込んだ一覧にあれば、そこへ飛んで強調する
  const [opened, setOpened] = useState<string | null>(null);
  const [highlighted, setHighlighted] = useState<string | null>(null);

  const useCache = useCallback(async () => {
    const items = await showCache();
    if (!items) return false;
    cursor.current = null;
    postsRef.current = items; // restored の件数に数えるため（初めの計測では、写しを出したのに count=0 と送っていた）
    setPosts(items);
    setMessage('圏外: 前回の内容');
    mark('offline', { count: items.length });
    return true;
  }, []);

  // 読み込み中なら、その Promise を返す（day88 ステップ4: 空の一覧の onEndReached が先に読み始めると、start の await がすぐ返り、
  // まだ 0 件のまま位置を戻そうとした）
  const loadingP = useRef<Promise<void> | null>(null);
  const loadMore = useCallback((): Promise<void> => {
    if (loadingP.current) return loadingP.current;
    if (cursor.current === null) return Promise.resolve();
    loadingP.current = loadPage().finally(() => { loadingP.current = null; });
    return loadingP.current;
  }, []);

  const loadPage = async () => {
    loading.current = true;
    try {
      const c = await client();
      if (!c) return;
      const first = cursor.current === undefined;
      const { data, response } = await c.GET('/timeline', { params: { query: { limit: 50, ...(cursor.current ? { cursor: cursor.current } : {}) } } });
      if (!data) {
        if (first && (await useCache())) return;
        setMessage(`/v2/timeline が失敗（${response.status}）`);
        return;
      }
      if (first) cacheFile().write(JSON.stringify(data.items)).catch(() => {});
      cursor.current = data.nextCursor;
      postsRef.current = [...postsRef.current, ...data.items];
      setPosts(postsRef.current);
      if (data.nextCursor === null) mark('end', { ...hermesHeap() });
    } catch (e) {
      if (cursor.current === undefined && (await useCache())) return;
      setMessage(String(e));
    } finally {
      loading.current = false;
    }
  };

  const start = useCallback(async () => {
    const [savedDraft, savedTop] = await Promise.all([AsyncStorage.getItem('sns.draft'), AsyncStorage.getItem('sns.topId')]);
    if (savedDraft) setDraft(savedDraft);
    try {
      if (!(await client())) { restoring.current = false; return; }
      setLoggedIn(true);
      await loadMore();
    } catch (e) {
      setLoggedIn(await hasRefresh());
      if (!(await useCache())) setMessage(String(e));
    }
    // 先頭だった行が読み込まれるまでページを送ってから、そこへ戻す
    let index = -1;
    if (savedTop) {
      while (!postsRef.current.some((p) => p.id === savedTop) && cursor.current) await loadMore();
      index = postsRef.current.findIndex((p) => p.id === savedTop);
      if (index >= 0) {
        await new Promise((r) => setTimeout(r, 100)); // FlatList が新しい data を受け取ってから
        list.current?.scrollToIndex({ index, animated: false });
      }
    }
    mark('restored', { draft: savedDraft ?? '', topId: savedTop ?? '', index, count: postsRef.current.length });
    setTimeout(() => { restoring.current = false; }, 500);
  }, [loadMore, useCache]);

  useEffect(() => { mark('first_screen'); markOta(); start(); }, [start]);
  useEffect(() => { requestAndRegister(); return onOpen((id) => setOpened(id)); }, []);
  useEffect(() => {
    if (!opened || posts.length === 0) return;
    const index = posts.findIndex((p) => p.id === opened);
    if (index >= 0) {
      setHighlighted(opened);
      list.current?.scrollToIndex({ index, animated: false });
    }
    mark('notif_opened_post', { postId: opened, found: index >= 0, count: posts.length });
    setOpened(null);
  }, [opened, posts]);

  const onDraft = (t: string) => {
    setDraft(t);
    AsyncStorage.setItem('sns.draft', t).then(() => mark('draft', { draft: t }));
  };

  // 見えている行のうち、いちばん上の行（ref に置いて、FlatList に毎回同じ関数を渡す）
  const onViewable = useRef(({ viewableItems }: { viewableItems: Array<{ item: any; index?: number | null }> }) => {
    if (restoring.current || viewableItems.length === 0) return;
    const top = viewableItems.reduce((a, b) => ((a.index ?? 0) <= (b.index ?? 0) ? a : b));
    AsyncStorage.setItem('sns.topId', top.item.id);
    mark('top', { topId: top.item.id, index: top.index });
  }).current;

  const onLogout = async () => {
    await logout();
    await Promise.all([AsyncStorage.removeItem('sns.draft'), AsyncStorage.removeItem('sns.topId')]);
    try { cacheFile().delete(); } catch {}
    setDraft(''); setPosts([]); postsRef.current = []; cursor.current = undefined; setLoggedIn(false);
    mark('logout');
  };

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
      postsRef.current = [data, ...postsRef.current];
      setPosts(postsRef.current);
      onDraft('');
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
      <Text style={styles.title} testID="title">SNS（React Native）{OTA_LABEL}</Text>
      {loggedIn ? (
        <View style={styles.compose}>
          <TextInput testID="draft" style={styles.input} placeholder="いまどうしてる？" value={draft} onChangeText={onDraft} />
          <Pressable testID="send" disabled={busy || !draft.trim()} onPress={send}><Text style={styles.button}>投稿</Text></Pressable>
          <Pressable testID="logout" onPress={onLogout}><Text style={styles.button}>ログアウト</Text></Pressable>
        </View>
      ) : (
        <Pressable testID="login" disabled={busy} onPress={onLogin}><Text style={styles.button}>SNS でログイン</Text></Pressable>
      )}
      {message ? <Text style={styles.error} testID="error">{message}</Text> : null}
      <FlatList
        ref={list}
        data={posts}
        onViewableItemsChanged={onViewable}
        viewabilityConfig={{ itemVisiblePercentThreshold: 50 }}
        onScrollToIndexFailed={({ index, averageItemLength }) => {
          // 行の高さが決まっていない所へは飛べないので、おおよその位置へ動かしてから、もう一度
          list.current?.scrollToOffset({ offset: averageItemLength * index, animated: false });
          setTimeout(() => list.current?.scrollToIndex({ index, animated: false }), 100);
        }}
        keyExtractor={(p) => p.id}
        renderItem={({ item, index }) => (
          <View testID={item.id === highlighted ? 'opened-post' : undefined}
            style={[styles.row, item.id === highlighted && styles.highlight]} onLayout={() => onRowLayout(item, index)}>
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
  highlight: { backgroundColor: '#fff3b0' },
});
