# day63 ステップ3: プロセスごとに5本のプール（fork の後に作る。Rails の ActiveRecord と同じ形）
require "pg"
require "connection_pool"
POOL = ConnectionPool.new(size: 5, timeout: 30) { PG.connect(host: "pg", dbname: "lab", user: "app", password: "app") }
run ->(env) {
  POOL.with { |c| c.exec("select pg_sleep(0.05)") }
  [200, {"content-type" => "text/plain"}, ["ok\n"]]
}
