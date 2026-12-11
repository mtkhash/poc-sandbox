// day4 の QR ページに gtag.js を埋めたもの（day78）。測定 ID は .env の GA_ID から差し込む
import fs from "node:fs";
import path from "node:path";
import express from "express";
import QRCode from "qrcode";

const dir = path.dirname(new URL(import.meta.url).pathname);
const GA_ID = process.env.GA_ID;
if (!GA_ID) throw new Error("GA_ID がない（day078/.env）");

const app = express();
// HTML は毎回読み直して ID を差し込む（ステップごとに HTML を書き換えるため）
app.get(["/", "/index.html"], (req, res) => {
  const html = fs.readFileSync(path.join(dir, "public/index.html"), "utf8").replaceAll("__GA_ID__", GA_ID);
  res.type("html").send(html);
});
app.use(express.static(path.join(dir, "public")));

app.get("/qr", async (req, res) => {
  const text = req.query.text;
  if (typeof text !== "string" || text.length === 0 || text.length > 500) {
    return res.status(400).json({ error: "text は 1〜500 文字" });
  }
  res.type("png").send(await QRCode.toBuffer(text, { type: "png", width: 300, margin: 2 }));
});

app.listen(3000, () => console.log("qr on :3000"));
