import assert from "node:assert/strict";
import { describe, it } from "node:test";
import {
  budgetProblem, campaignActions, campaignForm, campaignRequest, campaignStatus, consentComplete, consentLabel, consentRequest,
  emptyCampaign, serverMessage, utmProblems,
} from "../src/lib/campaign-rules.ts";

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

describe("the steps of a campaign", () => {
  it("offers sending only for an approved campaign", () => {
    for (const status of ["draft", "awaiting_approval", "rejected", "scheduled", "sending", "sent", "failed", "cancelled"]) {
      assert.equal(campaignActions(status, true).includes("send"), false, status);
    }
    assert.equal(campaignActions("approved", false).includes("send"), true);
  });

  it("offers a decision only to people who may take it", () => {
    assert.deepEqual(campaignActions("awaiting_approval", true), ["approve", "reject", "edit"]);
    assert.deepEqual(campaignActions("awaiting_approval", false), ["edit"]);
    assert.deepEqual(campaignActions("sent", true), []);
  });

  it("shows an unknown state as it is", () => {
    assert.equal(campaignStatus("paused").label, "paused");
    assert.equal(campaignStatus("awaiting_approval").label, "Awaiting approval");
  });
});

describe("the form of a campaign", () => {
  const good = { utm_source: "newsletter", utm_medium: "email", utm_campaign: "coffee_202701_launch", utm_content: "" };

  it("checks the UTM fields like the server", () => {
    assert.deepEqual(utmProblems(good), {});
    assert.deepEqual(utmProblems({ utm_source: "", utm_medium: "", utm_campaign: "", utm_content: "" }), {});
    const wrong = { utm_source: "News", utm_medium: "e mail", utm_campaign: "coffee_202713_launch", utm_content: "a@example.test" };
    assert.deepEqual(Object.keys(utmProblems(wrong)), ["utm_source", "utm_medium", "utm_campaign", "utm_content"]);
    assert.ok(utmProblems({ ...good, utm_source: "" }).utm_source);
    assert.ok(utmProblems({ ...good, utm_content: "a".repeat(101) }).utm_content);
  });

  it("starts with a budget of 0 and refuses less", () => {
    assert.equal(campaignRequest(emptyCampaign).planned_budget, 0);
    assert.equal(budgetProblem("0"), undefined);
    for (const amount of ["", "-1", "x"]) assert.ok(budgetProblem(amount), amount);
  });

  it("keeps the sender that it does not show", () => {
    const saved = { ...emptyCampaign, ...good, name: "A", subject: "B", planned_budget: 5, from_name: "Shop", from_email: "shop@example.test" };
    const request = campaignRequest(campaignForm(saved)) as Record<string, unknown>;
    assert.equal(request.from_name, "Shop");
    assert.equal(request.from_email, "shop@example.test");
    assert.equal(request.planned_budget, 5);
    assert.deepEqual(request.list_ids, []);
  });
});
