import { useCallback, useEffect, useRef, useState } from "react";

import { EditorModal } from "./components/EditorModal";
import { Grid } from "./components/Grid";
import { Stats } from "./components/Stats";
import * as backend from "./lib/backend";
import { defaultData, isValidShape, mergeRows, toMarkdown, type Day } from "./lib/tracker";

const EXAMPLE_DATA_FILE = "example.101projects-progress.json";

type Source = "backend" | "example" | "default";
const SOURCE_LABELS: Record<Source, string> = {
  backend: "Supabase（手元）から読み込み",
  example: `${EXAMPLE_DATA_FILE} から読み込み（サンプルデータ。ログインすると自分のデータになります）`,
  default: "初期データを表示中",
};

// day13 の app.js は、変数（data・user・editingDay）を書き換えた後に、自分で render() を呼んでいた。
// React では state を変えると、その state を使う部品が描き直される（render を呼び忘れる、がない）
export default function App() {
  const [user, setUser] = useState<backend.User | null>(null);
  const [data, setData] = useState<Day[]>(defaultData);
  const [source, setSource] = useState<Source>("default");
  const [editingDay, setEditingDay] = useState<number | null>(null);
  const [toast, setToast] = useState<string | null>(null);
  const toastTimer = useRef<ReturnType<typeof setTimeout>>(undefined);

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    clearTimeout(toastTimer.current);
    toastTimer.current = setTimeout(() => setToast(null), 4000);
  }, []);

  // ログインしている → DB の自分の分。していない → サンプルデータ（見るだけ）
  const load = useCallback(
    async (u: backend.User | null) => {
      if (u) {
        try {
          setData(mergeRows(await backend.loadDays()));
          setSource("backend");
        } catch (e) {
          showToast(`読み込みに失敗しました（${(e as Error).message}）`);
          setData(defaultData());
          setSource("default");
        }
        return;
      }
      try {
        const res = await fetch(EXAMPLE_DATA_FILE, { cache: "no-store" });
        const parsed: unknown = res.ok ? await res.json() : null;
        if (isValidShape(parsed)) {
          setData(parsed);
          setSource("example");
          return;
        }
      } catch {
        // サンプルデータもない
      }
      setData(defaultData());
      setSource("default");
    },
    [showToast],
  );

  // ログインの状態を見張る。部品が消える時（開発の時の StrictMode の2回目の描画も）に見張りを外す
  useEffect(
    () =>
      backend.onUserChange((u) => {
        setUser(u);
        void load(u);
      }),
    [load],
  );

  // マスを押した時。useCallback で同じ関数を使い回し、DayCell の memo が効くようにする
  const openEditor = useCallback(
    (day: number) => {
      if (!user) return showToast("編集するにはログインしてください");
      setEditingDay(day);
    },
    [user, showToast],
  );

  async function save(updated: Day) {
    try {
      await backend.saveDays([updated]);
    } catch (e) {
      return showToast(`保存に失敗しました（${(e as Error).message}）`);
    }
    // 変えた1日だけを新しいオブジェクトにし、ほかの100日は同じものを使う（DayCell の memo が描画を飛ばせる）
    setData((prev) => prev.map((d) => (d.day === updated.day ? updated : d)));
    setEditingDay(null);
  }

  function exportJSON() {
    const url = URL.createObjectURL(new Blob([JSON.stringify(data, null, 2)], { type: "application/json" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = "101projects-progress.json";
    a.click();
    URL.revokeObjectURL(url);
  }

  async function importJSON(file: File) {
    if (!user) return showToast("インポートするにはログインしてください");
    let parsed: unknown;
    try {
      parsed = JSON.parse(await file.text());
      if (!isValidShape(parsed)) throw new Error("invalid shape");
    } catch {
      return showToast("インポートに失敗しました（JSON形式を確認してください）");
    }
    try {
      await backend.saveDays(parsed);
    } catch (e) {
      return showToast(`インポートに失敗しました（${(e as Error).message}）`);
    }
    await load(user);
    showToast("インポートしました");
  }

  function exportMarkdown() {
    navigator.clipboard
      .writeText(toMarkdown(data))
      .then(() => showToast("Markdownをクリップボードにコピーしました"))
      .catch(() => showToast("コピーに失敗しました"));
  }

  const editing = editingDay === null ? null : data[editingDay - 1];

  return (
    <>
      <header>
        <h1>101projects 進捗トラッカー</h1>
        <p className="subtitle">2026-09-21 〜 2026-12-30・101日間の記録</p>
        <AuthBar user={user} onError={showToast} />
      </header>

      <Stats data={data} />

      <section className="controls">
        <button onClick={exportJSON}>JSONエクスポート</button>
        <label className="file-btn">
          JSONインポート
          <input
            type="file"
            accept="application/json"
            hidden
            onChange={(e) => {
              const file = e.target.files?.[0];
              if (file) void importJSON(file);
              e.target.value = "";
            }}
          />
        </label>
        <button onClick={exportMarkdown}>README用Markdownをコピー</button>
        {toast && <span className="toast">{toast}</span>}
      </section>

      <p className="source-badge">{SOURCE_LABELS[source]}</p>

      <Grid data={data} onOpen={openEditor} />

      {editing && (
        // key で、開くたびに入力欄の state を作り直す（前に開いた日の入力が残らないように）
        <EditorModal key={editing.day} entry={editing} onSave={save} onClose={() => setEditingDay(null)} />
      )}
    </>
  );
}

function AuthBar({ user, onError }: { user: backend.User | null; onError: (msg: string) => void }) {
  const [email, setEmail] = useState("me@example.test");
  const [password, setPassword] = useState("");
  if (user) {
    return (
      <p className="auth">
        <span>Supabase: {user.label} でログイン中</span> <button onClick={() => void backend.logout()}>ログアウト</button>
      </p>
    );
  }
  return (
    <form
      className="auth"
      onSubmit={(e) => {
        e.preventDefault();
        backend.login(email, password).catch((err: Error) => onError(`ログインに失敗しました（${err.message}）`));
      }}
    >
      <span>Supabase: ログインしていません</span>{" "}
      <input aria-label="メール" value={email} onChange={(e) => setEmail(e.target.value)} />{" "}
      <input aria-label="パスワード" type="password" value={password} onChange={(e) => setPassword(e.target.value)} />{" "}
      <button>ログイン</button>
    </form>
  );
}
