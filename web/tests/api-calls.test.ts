import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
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

// Every .ts and .tsx file under a folder, with its text.
function sourceFiles(dir: URL): { path: string; text: string }[] {
  const found: { path: string; text: string }[] = [];
  for (const name of readdirSync(dir)) {
    const child = new URL(name, dir);
    if (statSync(child).isDirectory()) {
      found.push(...sourceFiles(new URL(`${name}/`, dir)));
    } else if (/\.tsx?$/.test(name)) {
      found.push({ path: child.pathname, text: readFileSync(child, "utf8") });
    }
  }
  return found;
}

describe("no page shows made-up data", () => {
  const files = [
    ...sourceFiles(new URL("../src/app/", import.meta.url)),
    ...sourceFiles(new URL("../src/components/", import.meta.url)),
  ];

  const offenders = (pattern: RegExp) => files.filter((f) => pattern.test(f.text)).map((f) => f.path);

  it("has no default arrays or objects with rows in them", () => {
    assert.ok(files.length > 20, "the source folders were found");
    assert.deepEqual(offenders(/const default\w+(\s*:\s*[^=]+)?\s*=\s*(\[\s*[^\]\s]|\{\s*[^}\s])/), []);
  });

  it("has no mock or demo data", () => {
    assert.deepEqual(offenders(/\b(?:const|let|var)\s+(?:mock|demo|sample)\w*/i), []);
    assert.deepEqual(offenders(/\b(?:mock|demo)[A-Z]\w*\s*[:=]/), []);
  });

  it("does not hide a failed load behind initialData", () => {
    assert.deepEqual(offenders(/\binitialData\s*:/), []);
  });

  it("does not fall back to a default value when a request fails", () => {
    assert.deepEqual(offenders(/catch\s*(\([^)]*\))?\s*\{\s*return\s+(\{|\[|default)/), []);
    assert.deepEqual(offenders(/\|\|\s*default[A-Z]\w*/), []);
  });
});

describe("the email and integration pages", () => {
  const page = (name: string) => readFileSync(new URL(`../src/app/(dashboard)/${name}/page.tsx`, import.meta.url), "utf8");
  const service = readFileSync(new URL("../../api-go/internal/application/service/email_campaign_service.go", import.meta.url), "utf8");

  it("use the A/B test and analytics names of the server", () => {
    const email = page("email-campaigns");
    for (const name of ["campaign_id_a", "campaign_id_b", "campaign_name_a", "campaign_name_b", "test_metric", "total_sent"]) {
      assert.match(service, new RegExp(`json:"${name}"`));
      assert.ok(email.includes(name), name);
    }
    assert.match(email, /abTestsData\?\.ab_tests/);
  });

  it("keep the account for the link dialog after its menu closed", () => {
    assert.match(page("integrations"), /accountId: linkAccountId/);
  });
});
