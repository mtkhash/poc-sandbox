// 4. AES-GCM の復号で authTagLength を書かない（SNS の seal.ts の直す前と同じ形）
import { createDecipheriv } from "node:crypto";

export function decrypt(key: Buffer, b: Buffer): string {
  const d = createDecipheriv("aes-256-gcm", key, b.subarray(0, 12));
  d.setAuthTag(b.subarray(12, 28));
  return Buffer.concat([d.update(b.subarray(28)), d.final()]).toString("utf8");
}

// 5. 入力から作った正規表現（ReDoS）と、URL の中の値をそのまま HTML へ
export function render(url: URL): string {
  const re = new RegExp(url.searchParams.get("pattern") ?? "");
  document.body.innerHTML = "<p>" + url.searchParams.get("name") + "</p>";
  return re.source;
}

// 6. 5 と同じ中身を、ブラウザの URL（location）から直接読む形で
export function renderHere(): string {
  const url = new URL(location.href);
  const re = new RegExp(url.searchParams.get("pattern") ?? "");
  document.body.innerHTML = "<p>" + url.searchParams.get("name") + "</p>";
  return re.source;
}
