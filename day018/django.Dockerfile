# Django の実行用イメージ。mysqlclient（Django が公式に勧める MySQL のドライバー）は C の拡張なので、ビルドの道具と MySQL のクライアントのヘッダーが要る
FROM python:3.14-slim
RUN apt-get update && apt-get install -y --no-install-recommends build-essential pkg-config default-libmysqlclient-dev \
    && rm -rf /var/lib/apt/lists/*
COPY django/requirements.txt /tmp/requirements.txt
RUN pip install --no-cache-dir -r /tmp/requirements.txt
WORKDIR /app
