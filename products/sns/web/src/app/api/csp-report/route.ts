// CSP の違反の報告を受ける（day59 ステップ5）。ブラウザが送る形は2つ:
//   report-uri: application/csp-report の {"csp-report": {...}}（1件ずつ、すぐ）
//   report-to（Reporting API）: application/reports+json の [{type: "csp-violation", body: {...}}]（まとめて、遅れて）
// 誰でも送れる口なので、中身は信じずにログに出すだけ。大きさは 8KB まで
const MAX = 8 * 1024;

type Violation = { directive?: string; blocked?: string; document?: string; sample?: string; disposition?: string };

export async function POST(req: Request) {
  const text = await req.text();
  if (text.length > MAX) return new Response(null, { status: 413 });
  let v: Violation[] = [];
  try {
    const j = JSON.parse(text);
    if (Array.isArray(j)) {
      v = j.filter((r) => r?.type === "csp-violation").map((r) => ({
        directive: r.body?.effectiveDirective, blocked: r.body?.blockedURL, document: r.body?.documentURL,
        sample: r.body?.sample, disposition: r.body?.disposition,
      }));
    } else if (j?.["csp-report"]) {
      const r = j["csp-report"];
      v = [{ directive: r["effective-directive"] ?? r["violated-directive"], blocked: r["blocked-uri"], document: r["document-uri"],
        sample: r["script-sample"], disposition: r.disposition }];
    }
  } catch {
    return new Response(null, { status: 400 });
  }
  const via = req.headers.get("content-type")?.includes("reports+json") ? "report-to" : "report-uri";
  for (const x of v) console.log(JSON.stringify({ level: "WARN", msg: "csp violation", via, ...x }));
  return new Response(null, { status: 204 });
}
