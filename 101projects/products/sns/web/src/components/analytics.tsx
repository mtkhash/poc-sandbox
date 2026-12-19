import { headers } from "next/headers";
import { connection } from "next/server";

// GA4 のタグ（day78 ステップ4）。GA_ID（測定 ID）を付けた時だけ出す。既定は出さない。
// 殻（ビルドの時の HTML）に入れると、ビルドの時の環境変数で決まり、nonce も付かないので、<Suspense> の中で要求ごとに描く。
// 外の gtag.js は CSP の script-src に Google の宛先を足して許し（proxy.ts）、初期化のインラインは要求ごとの nonce で許す。
// SPA の遷移（Link・戻る）の page_view は、GA の拡張計測の「履歴の変化」が送る。自分でも送ると倍に数えられた（day78 ステップ4）
export async function Analytics() {
  await connection();
  const id = process.env.GA_ID;
  // 測定 ID の形（G-英数字）だけを通す。script の中と URL にそのまま入れるので、設定の誤りで HTML を壊さない（day95。CodeQL の js/bad-code-sanitization）
  if (!id || !/^G-[A-Z0-9]{4,20}$/.test(id)) return null;
  const nonce = (await headers()).get("x-nonce") ?? undefined;
  const init = `window.dataLayer=window.dataLayer||[];function gtag(){dataLayer.push(arguments);}gtag("js",new Date());gtag("config",${JSON.stringify(id)});`;
  return (
    <>
      <script async src={`https://www.googletagmanager.com/gtag/js?id=${id}`} nonce={nonce} />
      <script nonce={nonce} dangerouslySetInnerHTML={{ __html: init }} />
    </>
  );
}
