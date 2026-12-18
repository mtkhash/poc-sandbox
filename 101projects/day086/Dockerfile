# DuckDB の CLI と Node（ログを作る gen.mjs 用）を1つにした道具の箱
FROM node:22-bookworm-slim
ARG DUCKDB=v2.0.1
ADD https://github.com/duckdb/duckdb/releases/download/${DUCKDB}/duckdb-cli-linux-arm64.tar.gz /tmp/duckdb.tgz
RUN tar -xzf /tmp/duckdb.tgz -C /usr/local/bin && rm /tmp/duckdb.tgz && apt-get update && apt-get install -y --no-install-recommends postgresql-client time && rm -rf /var/lib/apt/lists/*
WORKDIR /work/day086
