# ベースイメージ: Node.js 24（LTS）入りの軽量Linux（Alpine）
FROM node:25-alpine

# 以降のコマンドを実行するコンテナ内の作業ディレクトリ
WORKDIR /app

# 依存定義だけ先にコピーしてインストールする。
# package*.json が変わらない限り、このレイヤーはキャッシュが使われ npm ci が再実行されない
COPY package*.json ./
RUN npm ci --omit=dev

# アプリのソースをコピー（ソースを変えた時はここから下だけ再ビルドされる）
COPY . .

ENV PORT=3000
# ドキュメント的な宣言。実際にホストへ公開するのは docker run -p
EXPOSE 3000

# rootではなく、公式イメージに用意されている一般ユーザーで実行する
USER node

CMD ["node", "server.js"]
