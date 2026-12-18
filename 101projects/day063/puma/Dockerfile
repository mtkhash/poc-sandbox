# day63 ステップ3: Puma（2プロセス × 5スレッド）と、プロセスごとのプール 5 本
FROM ruby:4.0-slim
RUN apt-get update && apt-get install -y --no-install-recommends build-essential libpq-dev && rm -rf /var/lib/apt/lists/* \
 && gem install puma rack pg connection_pool --no-document
WORKDIR /app
COPY config.ru puma.rb ./
CMD ["puma", "-C", "puma.rb"]
