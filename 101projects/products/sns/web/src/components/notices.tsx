"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";

// 自分宛ての知らせを画面に出す（day56 ステップ6）。
// HTTP/1.1 では1つのホストに開ける接続が6本までで、タブごとに EventSource を開くと7つ目のタブは画面ごと読めなかった（ステップ3）。
// そこで Web Locks で「代表」を1つだけ決め、代表のタブだけが /api/events を開き、受けた件を BroadcastChannel でほかのタブに配る。
// 代表が閉じると鍵が外れ、待っていたタブの1つが代表になる。新しい EventSource は Last-Event-ID のヘッダーを付けられないので、
// 全タブが覚えている「最後に受けた番号」を ?after= で渡し、BFF が Go への Last-Event-ID に替える

type Like = { postId: string; by: string };
type Msg =
  | { kind: "notice"; id: number; type: "like"; data: Like }
  | { kind: "last"; id: number }
  | { kind: "hello" }
  | { kind: "logout" };
type Toast = { key: number; text: string; href: string };

const CHANNEL = "sns-events";
const RETRY_MIN = 3_000;
const RETRY_MAX = 60_000;

export function Notices({ me }: { me: string }) {
  const [unread, setUnread] = useState(0);
  const [toasts, setToasts] = useState<Toast[]>([]);
  const seen = useRef(0); // 画面に出した最大の番号。代表とほかのタブで同じ件を2回出さない

  useEffect(() => {
    if (!("locks" in navigator) || typeof BroadcastChannel === "undefined") return;
    const bc = new BroadcastChannel(CHANNEL);
    const lock = new AbortController();
    let last = 0; // 最後に受けた番号（全タブで共有）
    let es: EventSource | null = null;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let release: (() => void) | undefined;
    let stopped = false;

    const remember = (id: number) => {
      if (id > last) last = id;
    };
    const show = (m: Extract<Msg, { kind: "notice" }>) => {
      remember(m.id);
      if (m.id <= seen.current) return;
      seen.current = m.id;
      setUnread((n) => n + 1);
      const t = { key: m.id, text: `${m.data.by} さんがいいねしました`, href: `/u/${me}` };
      setToasts((ts) => [...ts, t]);
      setTimeout(() => setToasts((ts) => ts.filter((x) => x.key !== t.key)), 5_000);
    };
    const stop = () => {
      stopped = true;
      clearTimeout(timer);
      es?.close();
      es = null;
      lock.abort(); // 待っているタブは鍵を待つのをやめる
      release?.(); // 代表なら鍵を外す
    };

    bc.onmessage = (e: MessageEvent<Msg>) => {
      const m = e.data;
      if (m.kind === "notice") show(m);
      else if (m.kind === "last") remember(m.id);
      // 後から開いたタブは、代表が配った番号を受けていない。尋ねられたら、知っている番号を答える
      else if (m.kind === "hello" && last > 0) bc.postMessage({ kind: "last", id: last } satisfies Msg);
      else if (m.kind === "logout") stop();
    };

    // ログアウトのボタン（layout の form[data-logout]）を押したら、ほかのタブにも閉じてもらう。BroadcastChannel は自分には届かない
    const onSubmit = (e: SubmitEvent) => {
      if ((e.target as Element | null)?.closest?.("form[data-logout]")) {
        bc.postMessage({ kind: "logout" } satisfies Msg);
        stop();
      }
    };
    document.addEventListener("submit", onSubmit, true);
    bc.postMessage({ kind: "hello" } satisfies Msg);

    const open = (attempt: number) => {
      if (stopped) return;
      es = new EventSource(last ? `/api/events?after=${last}` : "/api/events");
      es.onopen = () => {
        attempt = 0;
      };
      es.addEventListener("ready", (e) => {
        const id = Number((e as MessageEvent).lastEventId);
        remember(id);
        bc.postMessage({ kind: "last", id } satisfies Msg);
      });
      es.addEventListener("like", (e) => {
        const ev = e as MessageEvent<string>;
        const m: Msg = { kind: "notice", id: Number(ev.lastEventId), type: "like", data: JSON.parse(ev.data) as Like };
        bc.postMessage(m);
        show(m);
      });
      es.onerror = () => {
        // 切れただけ（CONNECTING）なら EventSource が自分で張り直す。CLOSED は 200 以外の応答で、もう張り直さない（ステップ2）
        if (!es || es.readyState !== EventSource.CLOSED) return;
        es.close();
        es = null;
        const wait = Math.min(RETRY_MIN * 2 ** attempt, RETRY_MAX);
        timer = setTimeout(async () => {
          // 401（ログアウト・期限切れ）なら開き直さない。502 などは開き直す
          const r = await fetch("/api/events?check=1", { cache: "no-store" }).catch(() => null);
          if (r?.status === 401) return stop();
          open(attempt + 1);
        }, wait);
      };
    };

    navigator.locks
      .request(CHANNEL, { signal: lock.signal }, () => {
        if (stopped) return;
        open(0);
        return new Promise<void>((r) => (release = r)); // 代表でいる間は鍵を持ち続ける。タブを閉じるとブラウザが外す
      })
      .catch(() => {}); // stop() で待つのをやめた時
    return () => {
      document.removeEventListener("submit", onSubmit, true);
      stop();
      bc.close();
    };
  }, [me]);

  return (
    <>
      {/* aria-label は中の文字（未読の数）を上書きするので付けない（day85 ステップ4）。名前は「知らせ 未読 2 件」 */}
      <button type="button" className="link notice-badge" onClick={() => setUnread(0)}>
        知らせ{unread > 0 && <span className="badge"><span className="sr-only"> 未読 </span>{unread}<span className="sr-only"> 件</span></span>}
      </button>
      <ul className="notice-toasts" aria-live="polite">
        {toasts.map((t) => (
          <li key={t.key} className="notice-toast">
            <Link href={t.href}>{t.text}</Link>
          </li>
        ))}
      </ul>
    </>
  );
}
