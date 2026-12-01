#!/bin/sh
# day71 ステップ2: 同じハンドラーを Connect（JSON・protobuf）・gRPC・gRPC-Web で呼び、応答のバイト数と、
# 存在しない投稿の GetPost の状態コード・結果の置き場所を見る。API は :8071（go run ./api）
set -eu
U=http://127.0.0.1:8071/board.v1.BoardService
T=$(mktemp -d)
# ListPostsRequest{page_size: 20} = 欄1（varint）= 08 14。gRPC 系は前に5バイトの包み（印 00 + 長さ 00000002）
printf '\010\024' > $T/list.pb
printf '\000\000\000\000\002\010\024' > $T/list.env
# GetPostRequest{id: 無い UUID} = 欄1（長さつき）= 0a 24 + 36字
NOID=019a1b2c-3d4e-7f00-8a1b-000000000000
{ printf '\012\044'; printf %s $NOID; } > $T/get.pb
{ printf '\000\000\000\000\046'; cat $T/get.pb; } > $T/get.env

row() { # 名前 本文のバイト数 ヘッダーのバイト数
  printf '| %s | %s | %s |\n' "$1" "$2" "$3"
}
echo "## ListPosts（20件）の応答"
echo "| 話し方 | 本文 B | ヘッダー B |"
echo "|---|---|---|"
r=$(curl -s -o $T/a -w '%{size_download} %{size_header}' -H 'Content-Type: application/json' --data '{"pageSize":20}' $U/ListPosts); row "Connect JSON" $r
r=$(curl -s -o $T/b -w '%{size_download} %{size_header}' -H 'Content-Type: application/proto' --data-binary @$T/list.pb $U/ListPosts); row "Connect protobuf" $r
r=$(curl -s -o $T/c -w '%{size_download} %{size_header}' --http2-prior-knowledge -H 'Content-Type: application/grpc' -H 'TE: trailers' --data-binary @$T/list.env $U/ListPosts); row "gRPC（h2c）" $r
r=$(curl -s -o $T/d -w '%{size_download} %{size_header}' -H 'Content-Type: application/grpc-web+proto' --data-binary @$T/list.env $U/ListPosts); row "gRPC-Web" $r
r=$(curl -s -o /dev/null -w '%{size_download} %{size_header}' -H 'Accept-Encoding: gzip' -H 'Content-Type: application/json' --data '{"pageSize":20}' $U/ListPosts); row "Connect JSON + gzip" $r
r=$(curl -s -o /dev/null -w '%{size_download} %{size_header}' -H 'Accept-Encoding: gzip' -H 'Content-Type: application/proto' --data-binary @$T/list.pb $U/ListPosts); row "Connect protobuf + gzip" $r
r=$(curl -s -o /dev/null -w '%{size_download} %{size_header}' -G --data-urlencode 'message={"pageSize":20}' --data encoding=json $U/ListPosts); row "Connect GET（JSON）" $r
echo
echo "gRPC の本文の先頭5バイト（包み）: $(head -c 5 $T/c | xxd -p)、残り $(($(wc -c < $T/c) - 5)) B（= Connect protobuf の本文 $(wc -c < $T/b) B）"
echo "gRPC-Web の本文の末尾: $(tail -c 60 $T/d | xxd -p | tr -d '\n')"
echo
echo "## 存在しない投稿の GetPost"
for p in connect-json grpc grpc-web; do
  echo "### $p"
  case $p in
    connect-json) curl -s -i -H 'Content-Type: application/json' --data "{\"id\":\"$NOID\"}" $U/GetPost ;;
    grpc) curl -s -i --http2-prior-knowledge -H 'Content-Type: application/grpc' -H 'TE: trailers' --data-binary @$T/get.env $U/GetPost | cat -v ;;
    grpc-web) curl -s -i -H 'Content-Type: application/grpc-web+proto' --data-binary @$T/get.env $U/GetPost | cat -v ;;
  esac
  echo; echo
done
cp $T/a /tmp/day71-list.json 2>/dev/null || true
rm -rf $T
