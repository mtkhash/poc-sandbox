// openapi.yaml から、外向けの仕様（/v1）を作る Redocly の decorator（day27 ステップ2）。
// 組み込みの filter-in は「印の値が違うもの」を消し、印のない操作は残すので、付け忘れが外に出る。ここでは逆に、
// x-public: true の付いた操作だけを残す（既定は出さない）。残した操作の security は API キーの方式だけにする
const METHODS = ["get", "put", "post", "delete", "patch", "head", "options", "trace"];

function publicOnly({ scheme = "apiKey", server } = {}) {
  return {
    Root: {
      leave(root) {
        for (const [path, item] of Object.entries(root.paths ?? {})) {
          for (const m of METHODS) {
            const op = item[m];
            if (!op) continue;
            if (op["x-public"] !== true) {
              delete item[m];
              continue;
            }
            delete op["x-public"];
            // /v1 の入口が足す上限（day27 ステップ3）。回数はどの操作にも、本文の大きさは本文のある操作に
            op.responses["429"] = { $ref: "#/components/responses/TooManyRequests" };
            if (op.requestBody) op.responses["413"] = { $ref: "#/components/responses/PayloadTooLarge" };
            // 操作に security がなければ、全体の既定（bearerJWT か apiKey: [read]）を引き継いでいる
            const reqs = op.security ?? root.security ?? [];
            op.security = reqs.filter((r) => scheme in r).map((r) => ({ [scheme]: r[scheme] }));
            if (op.security.length === 0) throw new Error(`${m.toUpperCase()} ${path}: x-public なのに ${scheme} がない`);
          }
          if (!METHODS.some((m) => item[m])) delete root.paths[path];
        }
        root.security = [{ [scheme]: ["read"] }];
        if (server) root.servers = [{ url: server }];
        for (const name of Object.keys(root.components?.securitySchemes ?? {})) {
          if (name !== scheme) delete root.components.securitySchemes[name];
        }
        const used = new Set(Object.values(root.paths).flatMap((i) => METHODS.flatMap((m) => i[m]?.tags ?? [])));
        root.tags = (root.tags ?? []).filter((t) => used.has(t.name));
      },
    },
  };
}

export default function plugin() {
  return { id: "sns", decorators: { oas3: { "public-only": publicOnly } } };
}
