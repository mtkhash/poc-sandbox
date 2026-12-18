// day37 ステップ5: HTTP の MCP サーバーに、TS の SDK で繋ぐ（キーは Authorization: Bearer で毎回送る）。
// 使う: SNS_API_KEY=… MCP_URL=http://127.0.0.1:8104/ node step5-client.ts
import { Client, StreamableHTTPClientTransport } from '@modelcontextprotocol/client';

const url = new URL(process.env.MCP_URL ?? 'http://127.0.0.1:8104/');
for (const mode of ['legacy', 'auto'] as const) {
  const client = new Client({ name: 'day37-http', version: '0.1.0' }, mode === 'legacy' ? {} : { versionNegotiation: { mode: 'auto' } });
  const transport = new StreamableHTTPClientTransport(url, { requestInit: { headers: { Authorization: `Bearer ${process.env.SNS_API_KEY}` } } });
  await client.connect(transport);
  const r = await client.callTool({ name: 'get_me', arguments: {} });
  console.log(`${mode}: 版 ${client.getNegotiatedProtocolVersion()}、セッション ${transport.sessionId ?? '(なし)'}、get_me → ${(r.content as { text: string }[])[0].text.slice(0, 60).trim()}`);
  await client.close();
}
