// day68 ステップ5: 最小の MCP Apps のホスト（ブラウザ側）。ext-apps の AppBridge で iframe の画面と話し、MCP サーバーへの中継は host.mjs の /rpc に頼む。
// トークンは host.mjs（サーバー側）だけが持ち、ブラウザにも iframe にも出さない。
import { AppBridge, PostMessageTransport, getToolUiResourceUri } from "@modelcontextprotocol/ext-apps/app-bridge";

const log = (s: string) => { const li = document.createElement("li"); li.textContent = s; document.getElementById("log")!.append(li); };
const rpc = async (method: string, params: any) => {
  const r = await fetch("/rpc", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ method, params }) });
  const j = await r.json();
  if (j.error) throw new Error(j.error.message);
  return j.result;
};

(async () => {
  // 1. 道具の一覧から、画面の付いた道具を探す
  const { tools } = await rpc("tools/list", {});
  const tool = tools.find((t: any) => t.name === "get_timeline");
  const uri = getToolUiResourceUri(tool)!;
  log(`get_timeline の画面: ${uri}`);
  // 2. 画面の HTML をリソースとして読む。CSP は中身の _meta.ui.csp に従う（connectDomains が空なら外へつながせない）
  const { contents } = await rpc("resources/read", { uri });
  const c = contents[0];
  const csp = c._meta?.ui?.csp ?? {};
  const connect = (csp.connectDomains ?? []).join(" ") || "'none'";
  const policy = `default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src ${(csp.resourceDomains ?? []).join(" ") || "'none'"} data:; connect-src ${connect}`;
  log(`mimeType=${c.mimeType} CSP: ${policy}`);
  // 3. サンドボックスの iframe（allow-scripts だけ。allow-same-origin なし → 出どころは opaque で、親の Cookie・DOM・localStorage に触れない）
  const iframe = document.createElement("iframe");
  iframe.setAttribute("sandbox", "allow-scripts");
  iframe.srcdoc = c.text.replace("<head>", `<head><meta http-equiv="Content-Security-Policy" content="${policy}">`);
  iframe.style.cssText = "width:100%;height:520px;border:1px solid #ccc";
  document.getElementById("app")!.append(iframe);

  // 4. AppBridge: 画面からの tools/call を MCP サーバーへ中継する（画面は道具の名前と引数だけを知る）
  const bridge = new AppBridge(null, { name: "day68 の手元のホスト", version: "0.1.0" }, { serverTools: {} });
  bridge.oncalltool = async (params) => { log(`画面から tools/call ${params.name} ${JSON.stringify(params.arguments)}`); return rpc("tools/call", params); };
  bridge.oninitialized = async () => {
    log("画面が initialized を送った。get_timeline を呼んで結果を渡す");
    const args = { limit: 5 };
    await bridge.sendToolInput({ arguments: args });
    await bridge.sendToolResult(await rpc("tools/call", { name: "get_timeline", arguments: args }));
  };
  await bridge.connect(new PostMessageTransport(iframe.contentWindow!, iframe.contentWindow!));
  log("AppBridge を接続した");
})().catch((e) => log("エラー: " + e.message));
