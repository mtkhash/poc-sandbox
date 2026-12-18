const path = require("node:path");
const crypto = require("node:crypto");
const express = require("express");
const multer = require("multer");
const { S3Client, PutObjectCommand } = require("@aws-sdk/client-s3");

const PORT = process.env.PORT || 3000;
const BUCKET_NAME = process.env.BUCKET_NAME;
const AWS_REGION = process.env.AWS_REGION || "ap-northeast-1";
const MAX_FILE_SIZE_MB = Number(process.env.MAX_FILE_SIZE_MB || 10);

if (!BUCKET_NAME) {
  console.error("環境変数 BUCKET_NAME が設定されていません");
  process.exit(1);
}

// EC2にアタッチしたIAMロールから自動でcredentialsを取得する
// （アクセスキーをコードや設定ファイルに書かない）
const s3 = new S3Client({ region: AWS_REGION });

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

    // ブラウザが渡すtext/*にはcharsetが付かず、UTF-8の日本語がS3上で文字化けするため明示する
    const contentType = req.file.mimetype.startsWith("text/")
      ? `${req.file.mimetype}; charset=utf-8`
      : req.file.mimetype;

    try {
      await s3.send(
        new PutObjectCommand({
          Bucket: BUCKET_NAME,
          Key: key,
          Body: req.file.buffer,
          ContentType: contentType,
        })
      );
      const url = `https://${BUCKET_NAME}.s3.${AWS_REGION}.amazonaws.com/${key}`;
      res.json({ url });
    } catch (e) {
      console.error(e);
      res.status(500).json({ error: "S3へのアップロードに失敗しました" });
    }
  });
});

app.listen(PORT, "127.0.0.1", () => {
  console.log(`file-uploader listening on http://127.0.0.1:${PORT}`);
});
