import assert from "node:assert/strict";
import { afterEach, describe, it } from "node:test";
import { LinkNotValidError, checkStop, checkUnsubscribe, stopSMS, unsubscribe } from "../src/lib/unsubscribe-api.ts";

const realFetch = globalThis.fetch;
afterEach(() => { globalThis.fetch = realFetch; });

function answer(status: number, body: unknown) {
  const calls: { url: string; method?: string }[] = [];
  globalThis.fetch = (async (url: string, init?: RequestInit) => {
    calls.push({ url, method: init?.method });
    return new Response(JSON.stringify(body), { status });
  }) as typeof fetch;
  return calls;
}

describe("the unsubscribe page", () => {
  it("only looks when it opens, and unsubscribes with a POST", async () => {
    const calls = answer(200, { unsubscribed: false });
    assert.deepEqual(await checkUnsubscribe("a b"), { unsubscribed: false });
    await unsubscribe("a b");
    const url = "/api/go/v1/email/unsubscribe?token=a%20b";
    assert.deepEqual(calls, [{ url, method: "GET" }, { url, method: "POST" }]);
  });

  it("does the same for the link in an SMS", async () => {
    const calls = answer(200, { unsubscribed: false });
    await checkStop("a/b");
    await stopSMS("a/b");
    const url = "/api/go/v1/sms/stop?code=a%2Fb";
    assert.deepEqual(calls, [{ url, method: "GET" }, { url, method: "POST" }]);
  });

  it("tells a bad link from a server that does not answer", async () => {
    answer(400, { error: "x" });
    await assert.rejects(checkUnsubscribe(""), LinkNotValidError);
    answer(500, { error: "x" });
    await assert.rejects(unsubscribe("a"), (error: Error) => !(error instanceof LinkNotValidError));
  });
});
