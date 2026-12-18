#!/bin/sh
# ステップ4: 10 万行を、ラベルの数を変えて入れる。$1=名前 $2=CARD の値（空でラベルなし）
ready() { for i in $(seq 1 40); do [ "$(curl -s -o /dev/null -w '%{http_code}' localhost:3153/ready)" = 200 ] && return; perl -e 'select undef,undef,undef,1'; done; }
docker compose up -d --force-recreate lgtm 2>&1 | tail -1; ready
echo "=== $1  max_global_streams=$(curl -s localhost:3153/config | awk '/max_global_streams_per_user/{print $2}')"
CARD=$2 node step2.mjs loki 100000
perl -e 'select undef,undef,undef,3'
curl -s localhost:3153/metrics | grep -E '^loki_(discarded_samples_total|ingester_memory_streams\{|ingester_memory_chunks |distributor_lines_received_total)' | sed -E 's/\{.*reason="([a-z_]*)".*\}/ \1/; s/\{[^}]*\}//'
docker compose exec -T lgtm sh -c 'for p in /proc/[0-9]*; do n=$(tr "\0" " " <$p/cmdline | cut -c1-20); r=$(awk "/VmRSS/{print int(\$2/1024)}" $p/status 2>/dev/null); case "$n" in *loki*) echo "loki RSS ${r}MiB";; esac; done'
curl -s -X POST localhost:3153/flush >/dev/null; perl -e 'select undef,undef,undef,12'
docker compose exec -T lgtm sh -c 'cd /data/loki; echo "chunks $(du -sk chunks | cut -f1)KB files=$(find chunks -type f | wc -l) tsdb=$(du -sk tsdb-shipper-active tsdb-shipper-cache | awk "{s+=\$1}END{print s}")KB"'
curl -s localhost:3153/metrics | grep -E '^loki_ingester_(chunk_stored_bytes_total|chunks_stored_total|chunk_entries_sum)' | awk '{print $1,$2}' | sed -E 's/\{[^}]*\}//'
node -e "
const n=BigInt(Date.now())*1000000n, h=3600n*1000000000n;
const q=async(l,query)=>{const u='http://127.0.0.1:3153/loki/api/v1/query_range?'+new URLSearchParams({query,start:String(n-2n*h),end:String(n),limit:'500'});const ts=[];let j;for(let i=0;i<4;i++){const t=performance.now();j=await (await fetch(u)).json();ts.push(performance.now()-t)}const c=(j.data?.result??[]).reduce((a,s)=>a+s.values.length,0);console.log(l,Math.round(ts.slice(1).sort((a,b)=>a-b)[1])+'ms','行',c,'読',j.data?.stats?.summary?.totalLinesProcessed,'chunks',j.data?.stats?.querier?.store?.totalChunksDownloaded ?? j.data?.stats?.querier?.store?.chunksDownloadTime)};
(async()=>{await q('user_id メタデータ','{service_name=~\".+\"} | user_id=\"u006387\"');await q('user_id ラベル','{service_namespace=\"u006387\"}');await q('全部で語','{service_name=~\".+\"} |= \"pool exhausted\"');await q('1 サービス','{service_name=\"mailer\"} |= \"pool exhausted\"')})()"
