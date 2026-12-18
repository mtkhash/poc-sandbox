"use client";

import { useEffect } from "react";

// Service Worker を登録する（day87 ステップ1）。SW の activate の clients.claim() で、登録したページの次の要求から SW が受ける。
// ログアウトのボタン（form[data-logout]）を押したら、SW にページの写しを消させる。消さないと、ログアウトの後に
// 圏外で / を開いた時、前の人のタイムラインが出た。期限切れなどボタンを通らない時は、SW がログインへの 307 を見て消す
export function SwRegister() {
  useEffect(() => {
    if (!("serviceWorker" in navigator)) return;
    navigator.serviceWorker.register("/sw.js").catch((e) => console.error("sw register", e));
    const onSubmit = (e: SubmitEvent) => {
      if ((e.target as HTMLElement).matches("form[data-logout]")) navigator.serviceWorker.controller?.postMessage({ type: "logout" });
    };
    document.addEventListener("submit", onSubmit, true);
    return () => document.removeEventListener("submit", onSubmit, true);
  }, []);
  return null;
}
