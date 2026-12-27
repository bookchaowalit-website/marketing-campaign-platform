import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { expiresSoon, sessionRefused } from "../src/lib/session.ts";

const now = Date.UTC(2026, 0, 1);
/** Three parts like a signed session, with nothing secret in it. */
const madeUp = (claims: object) => ["head", Buffer.from(JSON.stringify(claims)).toString("base64url"), "sign"].join(".");

describe("the session", () => {
  it("is refreshed only when it is about to end", () => {
    assert.equal(expiresSoon(madeUp({ exp: now / 1000 + 3600 }), 5, now), false);
    assert.equal(expiresSoon(madeUp({ exp: now / 1000 + 60 }), 5, now), true);
    assert.equal(expiresSoon(madeUp({}), 5, now), true);
    assert.equal(expiresSoon("nonsense", 5, now), true);
  });

  it("ends when the server refuses it, not on a limit or an outage", () => {
    assert.equal(sessionRefused({ response: { status: 401 } }), true);
    for (const error of [{ response: { status: 429 } }, { response: { status: 502 } }, new Error("offline"), null]) {
      assert.equal(sessionRefused(error), false);
    }
  });
});
