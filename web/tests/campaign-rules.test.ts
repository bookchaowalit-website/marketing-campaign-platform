import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { consentComplete, consentLabel, consentRequest, serverMessage } from "../src/lib/campaign-rules.ts";

describe("consent in the pages", () => {
  it("needs a source, a wording version and a time that has passed", () => {
    const complete = { source: "form", wording: "v1", time: "2026-01-02T10:00" };
    assert.equal(consentComplete(complete), true);
    for (const missing of [{ source: " " }, { wording: "" }, { time: "" }, { time: "2999-01-01T00:00" }]) {
      assert.equal(consentComplete({ ...complete, ...missing }), false, JSON.stringify(missing));
    }
    assert.deepEqual(consentRequest({ ...complete, source: " form " }), {
      source: "form", wording_version: "v1", obtained_at: new Date("2026-01-02T10:00").toISOString(),
    });
  });

  it("never shows a missing record as agreed", () => {
    assert.equal(consentLabel({ consent_state: "unknown", status: "active" }).label, "Not recorded");
    assert.equal(consentLabel({ consent_state: "granted", status: "active" }).label, "Agreed");
    assert.equal(consentLabel({ consent_state: "granted", status: "bounced" }).color, "warning");
    assert.equal(consentLabel({ consent_state: "withdrawn", status: "unsubscribed" }).label, "Unsubscribed");
  });
});

describe("a refused request", () => {
  it("shows the reason of the server when there is one", () => {
    assert.equal(serverMessage({ response: { data: { error: "why" } } }, "no"), "why");
    assert.equal(serverMessage(new Error("network"), "no"), "no");
    assert.equal(serverMessage({ response: { data: { error: { a: 1 } } } }, "no"), "no");
  });
});
