const path = require("node:path");
const crypto = require("node:crypto");
const express = require("express");
const multer = require("multer");
const { Storage } = require("@google-cloud/storage");

const PORT = process.env.PORT || 3000;
const BUCKET_NAME = process.env.BUCKET_NAME;
const MAX_FILE_SIZE_MB = Number(process.env.MAX_FILE_SIZE_MB || 10);

if (!BUCKET_NAME) {
  console.error("環境変数 BUCKET_NAME が設定されていません");
  process.exit(1);
}

// GCEにアタッチしたサービスアカウントから自動でcredentialsを取得する
// （キーファイルをコードや設定ファイルに書かない）
const storage = new Storage();
const bucket = storage.bucket(BUCKET_NAME);

const upload = multer({
  storage: multer.memoryStorage(),
  limits: { fileSize: MAX_FILE_SIZE_MB * 1024 * 1024 },
});

const app = express();
app.use(express.static(path.join(__dirname, "public")));

app.post("/upload", (req, res) => {
  upload.single("file")(req, res, async (err) => {
    if (err instanceof multer.MulterError && err.code === "LIMIT_FILE_SIZE") {
      return res
        .status(413)
        .json({ error: `ファイルサイズが上限（${MAX_FILE_SIZE_MB}MB）を超えています` });
    }
    if (err) {
      console.error(err);
      return res.status(400).json({ error: "アップロードに失敗しました" });
    }
    if (!req.file) {
      return res.status(400).json({ error: "ファイルが選択されていません" });
    }

    const ext = path.extname(req.file.originalname);
    const key = `${crypto.randomUUID()}${ext}`;

    // ブラウザが渡すtext/*にはcharsetが付かず、UTF-8の日本語が文字化けするため明示する
    const contentType = req.file.mimetype.startsWith("text/")
      ? `${req.file.mimetype}; charset=utf-8`
      : req.file.mimetype;

    try {
      await bucket.file(key).save(req.file.buffer, {
        contentType,
        resumable: false,
      });
      const url = `https://storage.googleapis.com/${BUCKET_NAME}/${key}`;
      res.json({ url });
    } catch (e) {
      console.error(e);
      res.status(500).json({ error: "Cloud Storageへのアップロードに失敗しました" });
    }
  });
});

app.listen(PORT, "127.0.0.1", () => {
  console.log(`file-uploader (GCP) listening on http://127.0.0.1:${PORT}`);
});
