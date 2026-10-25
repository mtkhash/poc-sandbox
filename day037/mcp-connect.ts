// day37 ステップ4: 自作の MCP クライアントの共通部分。SNS の MCP サーバー（Go、stdio）に、SDK で繋ぐ。
import { Client } from '@modelcontextprotocol/client';
import { StdioClientTransport } from '@modelcontextprotocol/client/stdio';

export type Mode = 'legacy' | 'auto' | 'pin';

// mode: legacy = 従来の initialize の握手（SDK の既定）、auto = server/discover で試して合わなければ legacy、pin = 2026-07-28 に固定
export async function connect(mode: Mode) {
  const client = new Client(
    { name: 'day37-client', version: '0.1.0' },
    mode === 'legacy' ? {} : { versionNegotiation: { mode: mode === 'pin' ? { pin: '2026-07-28' } : 'auto' } },
  );
  const transport = new StdioClientTransport({
    command: 'sh',
    args: ['-c', 'cd ../products/sns/mcp && exec go run .'],
    env: { ...process.env, SNS_API_KEY: process.env.SNS_API_KEY ?? '' } as Record<string, string>,
    stderr: 'inherit',
  });
  await client.connect(transport);
  return client;
}
