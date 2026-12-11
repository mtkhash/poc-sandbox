"use client";

import { usePathname, useSearchParams } from "next/navigation";
import { useEffect } from "react";

declare global {
  interface Window {
    gtag?: (...args: unknown[]) => void;
  }
}

// 自分で page_view を送る昔からのやり方（day78 ステップ4。GA_SPA=manual の時だけ）。
// URL（パスとクエリ）が変わるたびに送る。拡張計測の「履歴の変化」が ON のままだと、gtag.js も送る
export function GaPageViews() {
  const path = usePathname();
  const search = useSearchParams().toString();
  useEffect(() => {
    window.gtag?.("event", "page_view", { page_location: location.href, page_title: document.title });
  }, [path, search]);
  return null;
}
