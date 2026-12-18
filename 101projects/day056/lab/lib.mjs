// day56 の実験で共通の道具。Go（8101）を JWT で直に呼ぶ・画面（8100）でログインして Cookie を取る・SSE を読む
import { chromium } from "playwright";

export const GO = "http://127.0.0.1:8101";
export const WEB = "http://localhost:8100";

export async function call(method, path, body, token) {
  const res = await fetch(GO + path, {
    method,
    headers: { "Content-Type": "application/json", ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const text = await res.text();
  return { status: res.status, body: text ? JSON.parse(text) : null };
}

// login は、利用者を作り（あれば何もしない）、Go のアクセストークンを返す
export async function login(name, pw = `${name}-password-day56-xyz`) {
  await call("POST", "/users", { name, displayName: name, password: pw });
  const r = await call("POST", "/tokens", { name, password: pw });
  if (r.status !== 200) throw new Error(`login ${name}: ${r.status}`);
  return r.body.accessToken;
}

// cookie は、画面からログインして、BFF の Cookie（Cookie ヘッダーの値）を返す
export async function cookie(name, pw = `${name}-password-day56-xyz`) {
  const browser = await chromium.launch();
  const page = await browser.newPage();
  await page.goto(`${WEB}/login`);
  await page.fill('input[name="name"]', name);
  await page.fill('input[name="password"]', pw);
  await page.click('button:has-text("ログイン")');
  await page.waitForURL(`${WEB}/`);
  const c = await page.context().cookies();
  await browser.close();
  return c.map((x) => `${x.name}=${x.value}`).join("; ");
}

// open は、SSE を開き、届いた塊（chunk）ごとに onChunk(受け取った時刻, 文字列) を呼ぶ。closed は切れた時に解決する
export async function open(url, headers, onChunk) {
  const ctrl = new AbortController();
  const t0 = performance.now();
  const res = await fetch(url, { headers: { Accept: "text/event-stream", ...headers }, signal: ctrl.signal });
  const info = { status: res.status, headersAt: performance.now() - t0, headers: Object.fromEntries(res.headers) };
  const reader = res.body.getReader();
  const dec = new TextDecoder();
  const closed = (async () => {
    try {
      for (;;) {
        const { done, value } = await reader.read();
        if (done) return { how: "end", at: performance.now() - t0 };
        onChunk(performance.now(), dec.decode(value, { stream: true }));
      }
    } catch (e) {
      return { how: e.name, at: performance.now() - t0 };
    }
  })();
  return { info, closed, close: () => ctrl.abort() };
}

export const median = (a) => [...a].sort((x, y) => x - y)[Math.floor(a.length / 2)];
export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
