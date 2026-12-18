// 3つの握手（legacy・auto・pin）で繋ぎ、版・道具の一覧・呼び出しを見る
import { connect, type Mode } from './mcp-connect.ts';

for (const mode of ['legacy', 'auto', 'pin'] as Mode[]) {
  const t0 = performance.now();
  const client = await connect(mode);
  const ms = Math.round(performance.now() - t0);
  console.log(`\n== ${mode}: 版 ${client.getNegotiatedProtocolVersion()}、サーバー ${JSON.stringify(client.getServerVersion())}、接続 ${ms} ms`);
  const { tools } = await client.listTools();
  console.log('道具:', tools.map((t) => `${t.name}${t.annotations?.readOnlyHint ? '(読)' : ''}`).join(' '));
  const lp = tools.find((t) => t.name === 'list_user_posts')!;
  console.log('list_user_posts の入力:', JSON.stringify(lp.inputSchema.properties));
  const ok = await client.callTool({ name: 'get_profile', arguments: { name: 'carol' } });
  console.log('get_profile carol → isError:', ok.isError ?? false, JSON.stringify(ok.content).slice(0, 90));
  const ng = await client.callTool({ name: 'list_user_posts', arguments: { name: 'bob' } });
  console.log('list_user_posts bob → isError:', ng.isError ?? false, JSON.stringify(ng.content));
  const bad = await client.callTool({ name: 'get_me', arguments: { x: 1 } }).then(
    (r) => `結果 isError=${r.isError}`,
    (e) => `例外 ${e?.constructor?.name}: ${String(e.message).slice(0, 100)}`,
  );
  console.log('get_me に余計な引数 →', bad);
  await client.close();
}
