# Rails の開発用イメージ。Ruby 4.0 の公式イメージに、ネイティブ拡張のビルドに要るものを足す（trilogy は openssl のヘッダー、psych は libyaml）
FROM ruby:4.0-slim
RUN apt-get update && apt-get install -y --no-install-recommends build-essential libyaml-dev libssl-dev git curl \
    && rm -rf /var/lib/apt/lists/*
RUN gem install rails -v 8.1.4
WORKDIR /app
