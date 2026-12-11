import { headers } from "next/headers";
import { connection } from "next/server";
import { GaPageViews } from "./ga-pageviews";

// GA4 のタグ（day78 ステップ4）。GA_ID（測定 ID）を付けた時だけ出す。既定は出さない。
// 殻（ビルドの時の HTML）に入れると、ビルドの時の環境変数で決まり、nonce も付かないので、<Suspense> の中で要求ごとに描く。
// 外の gtag.js は CSP の script-src に Google の宛先を足して許し（proxy.ts）、初期化のインラインは要求ごとの nonce で許す。
// GA_SPA=manual: 拡張計測（履歴の変化）に加えて、usePathname の変化でも自分で page_view を送る（二重になるかを見るため）
export async function Analytics() {
  await connection();
  const id = process.env.GA_ID;
  if (!id) return null;
  const nonce = (await headers()).get("x-nonce") ?? undefined;
  const init = `window.dataLayer=window.dataLayer||[];function gtag(){dataLayer.push(arguments);}gtag("js",new Date());gtag("config",${JSON.stringify(id)});`;
  return (
    <>
      <script async src={`https://www.googletagmanager.com/gtag/js?id=${id}`} nonce={nonce} />
      <script nonce={nonce} dangerouslySetInnerHTML={{ __html: init }} />
      {process.env.GA_SPA === "manual" && <GaPageViews />}
    </>
  );
}
