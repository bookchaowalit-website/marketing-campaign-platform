import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { describe, it } from "node:test";
import { toCamel, toSnake } from "../src/lib/field-names.ts";

const lib = new URL("../src/lib/", import.meta.url);
const router = readFileSync(new URL("../../api-go/internal/delivery/http/router.go", import.meta.url), "utf8");

describe("calls to the Go API", () => {
  it("never repeat /api: the client's base address already ends with it", () => {
    for (const file of readdirSync(lib).filter((name) => name.endsWith(".ts"))) {
      const calls = readFileSync(new URL(file, lib), "utf8").split("\n").filter((line) => !line.trim().startsWith("//"));
      const wrong = calls.filter((line) => /(apiGo|apiPython|camelApi)\.\w+\(\s*[`'"]\/api/.test(line));
      assert.deepEqual(wrong, [], `${file} would call /api/api/...`);
    }
  });

  it("send the field names the server reads, and read the ones it sends", () => {
    assert.deepEqual(toSnake({ apiKey: "k", platformAccountId: "1", state: "s" }), { api_key: "k", platform_account_id: "1", state: "s" });
    const sent = { total: 1, accounts: [{ total_earnings: 5, last_sync_at: null, platform_stats: [{ account_count: 2 }] }] };
    assert.deepEqual(toCamel(sent), { total: 1, accounts: [{ totalEarnings: 5, lastSyncAt: null, platformStats: [{ accountCount: 2 }] }] });
    assert.deepEqual(toSnake(toCamel(sent)), sent);
    assert.equal(toSnake(undefined), undefined);
  });

  it("the email page has no made-up campaigns to show when real ones are missing", () => {
    const page = readFileSync(new URL("../src/app/(dashboard)/email-campaigns/page.tsx", import.meta.url), "utf8");
    assert.doesNotMatch(page, /const default\w+ = \[/);
  });

  it("the server still has its routes under /api/v1", () => {
    assert.match(router, /Group\("\/api\/v1"\)/);
  });
});
