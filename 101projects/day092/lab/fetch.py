# マージ済みの PR を、コミットの時刻・変えたパスと一緒に取る（day92 ステップ1）
import json, subprocess
Q = """query($c:String){repository(owner:"mtkhash",name:"101projects"){pullRequests(states:MERGED,first:50,after:$c,orderBy:{field:CREATED_AT,direction:ASC}){
 pageInfo{hasNextPage endCursor}
 nodes{number title createdAt mergedAt headRefName author{login} mergeCommit{oid}
  commits(first:100){totalCount nodes{commit{authoredDate committedDate messageHeadline}}}
  files(first:100){totalCount nodes{path}}}}}}"""
out, cur = [], None
while True:
    args = ["gh","api","graphql","-f",f"query={Q}"] + (["-f",f"c={cur}"] if cur else [])
    r = json.loads(subprocess.check_output(args))["data"]["repository"]["pullRequests"]
    out += r["nodes"]
    if not r["pageInfo"]["hasNextPage"]: break
    cur = r["pageInfo"]["endCursor"]
json.dump(out, open("day092/lab/prs.json","w"), ensure_ascii=False, indent=1)
print(len(out))
