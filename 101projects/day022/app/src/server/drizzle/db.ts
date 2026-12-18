import "server-only";
import { drizzle } from "drizzle-orm/node-postgres";
import { Pool } from "pg";

import { env } from "~/env";
import * as schema from "./schema";

// Prisma（@prisma/adapter-pg）とは別に、node-postgres の接続のプールをもう1つ持つ（比べるためだけ）
const globalForDrizzle = globalThis as unknown as { drizzlePool: Pool | undefined };
const pool = globalForDrizzle.drizzlePool ?? new Pool({ connectionString: env.DATABASE_URL });
if (env.NODE_ENV !== "production") globalForDrizzle.drizzlePool = pool;

export const ddb = drizzle(pool, { schema });
