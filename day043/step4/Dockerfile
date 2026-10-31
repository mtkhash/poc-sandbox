# PostgreSQL 17 に Patroni（PGDG の apt）を足す
FROM postgres:17
RUN apt-get update && apt-get install -y --no-install-recommends patroni python3-etcd && rm -rf /var/lib/apt/lists/*
COPY patroni.yml /etc/patroni.yml
COPY start.sh /start.sh
USER postgres
ENTRYPOINT ["/start.sh"]
