import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { connection } from "next/server";
import { authorizationUrl, enabled, FLOW_COOKIE } from "~/lib/oidc";
import { sealValue } from "~/lib/seal";

// Google でのログインを始める（day29）。state・nonce・PKCE の verifier を作って Cookie に預け、Google のログイン画面へ送る
export async function GET(req: Request) {
  // リクエストを読まない GET は、ビルドの時に1回だけ動かして作り置きされ、環境変数のない時の 307（設定されていない）が返り続けた。
  // ここでリクエストごとに動かす（state などは毎回違う値でなければならない）
  await connection();
  if (!enabled()) redirect("/login?error=google-disabled");
  const mode = new URL(req.url).searchParams.get("mode") === "link" ? "link" : "login";
  const { url, flow } = await authorizationUrl(mode);
  (await cookies()).set(FLOW_COOKIE, sealValue("oidc", flow), {
    httpOnly: true,
    secure: true,
    // Google から戻る時はトップレベルの GET（別のサイトからの移動）。strict だと付かないので lax
    sameSite: "lax",
    path: "/auth/google",
    maxAge: 600, // 10分でログインを終えなければ、やり直し
  });
  redirect(url);
}
