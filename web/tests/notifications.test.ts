import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { describe, it } from "node:test";
import { notificationSeverity, relativeTime } from "../src/lib/notifications.ts";

const read = (path: string) => readFileSync(new URL(path, import.meta.url), "utf8");

describe("notifications", () => {
  it("knows every type that the database stores, and has a page behind every link", () => {
    const migration = read("../../api-go/migrations/023_notifications.up.sql");
    const types = migration.match(/CHECK \(type IN \(([^)]+)\)/)![1].match(/\w+/g)!;
    assert.equal(types.length, 5);
    for (const type of types) assert.notEqual(notificationSeverity(type), "info", type);
    const links = [...migration.matchAll(/notify_campaign_state\('.*'(\/[a-z-]+)'\)/g)].map((match) => match[1]);
    assert.equal(links.length, 5);
    for (const link of links) assert.ok(existsSync(new URL(`../src/app/(dashboard)${link}/page.tsx`, import.meta.url)), link);
  });

  it("does not fail on a type that it does not know", () => {
    assert.equal(notificationSeverity("new"), "info");
  });

  it("come from the server and are not kept in the page", () => {
    assert.match(read("../src/hooks/useNotifications.ts"), /notificationApi\.list/);
    assert.doesNotMatch(read("../src/components/NotificationBell.tsx"), /useState<Notification/);
  });

  it("tells how long ago", () => {
    const now = new Date("2027-01-10T12:00:00Z");
    assert.equal(relativeTime("2027-01-10T11:59:40Z", now), "just now");
    assert.equal(relativeTime("2027-01-10T11:59:00Z", now), "1 minute ago");
    assert.equal(relativeTime("2027-01-10T09:00:00Z", now), "3 hours ago");
    assert.equal(relativeTime("2027-01-08T12:00:00Z", now), "2 days ago");
  });
});
