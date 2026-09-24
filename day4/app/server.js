const path = require("node:path");
const express = require("express");
const QRCode = require("qrcode");

const PORT = process.env.PORT || 3000;
const MAX_TEXT_LENGTH = 500;

const app = express();
app.use(express.static(path.join(__dirname, "public")));

// GET /qr?text=... → QRコードのPNG画像を返す
app.get("/qr", async (req, res) => {
  const text = req.query.text;
  if (typeof text !== "string" || text.length === 0) {
    return res.status(400).json({ error: "text パラメータを指定してください" });
  }
  if (text.length > MAX_TEXT_LENGTH) {
    return res
      .status(400)
      .json({ error: `text は${MAX_TEXT_LENGTH}文字以内にしてください` });
  }

  try {
    const png = await QRCode.toBuffer(text, { type: "png", width: 300, margin: 2 });
    res.type("png").send(png);
  } catch (e) {
    console.error(e);
    res.status(500).json({ error: "QRコードの生成に失敗しました" });
  }
});

// コンテナの外（ホスト）からアクセスできるよう、127.0.0.1ではなく全インターフェースで待ち受ける
const server = app.listen(PORT, "0.0.0.0", () => {
  console.log(`qr-api listening on port ${PORT}`);
});

// コンテナ内ではPID 1として動くため、シグナルを自分で処理しないとCtrl+C（SIGINT）や
// docker stop（SIGTERM）を無視してしまう。受け取ったら新規接続を止めて終了する
for (const signal of ["SIGINT", "SIGTERM"]) {
  process.on(signal, () => {
    console.log(`${signal} を受信、シャットダウンします`);
    server.close(() => process.exit(0));
  });
}
