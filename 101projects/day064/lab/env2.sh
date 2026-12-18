# day64 ステップ2: 二重にした構成の環境変数。 . ./env2.sh してから docker compose ...
export GO_API_URL=http://lb:8080
export CACHE_REDIS_URL=redis://redis:6379
export EDGE_WEB_UPSTREAMS="server web:3000; server web2:3000;"
export DATABASE_URL_SOCIAL_READ=postgres://sns_social:sns_social@db-replica:5432/sns
export RATE_REDIS_URL=redis://redis:6379
export NOTICE_REDIS_URL=redis://redis:6379
export SPOF_POOL=30
export COMPOSE_PROFILES=web,web2,lb,replica
