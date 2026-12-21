import { describe, expect, it } from "vitest";
import {
  buildCommands,
  createSequence,
  isTypingTarget,
  looksLikeOnion,
  withScheme,
} from "./palette.js";

const host = "a".repeat(56) + ".onion";

describe("looksLikeOnion", () => {
  it("accepts v3 addresses with or without scheme and path", () => {
    expect(looksLikeOnion(host)).toBe(true);
    expect(looksLikeOnion(`http://${host}/forum?x=1`)).toBe(true);
    expect(looksLikeOnion(`https://${host}:8080/`)).toBe(true);
  });
  it("rejects v2, clearnet and malformed hosts", () => {
    expect(looksLikeOnion("abcdefghijklmnop.onion")).toBe(false);
    expect(looksLikeOnion("example.com")).toBe(false);
    expect(looksLikeOnion("1".repeat(56) + ".onion")).toBe(false);
  });
  it("adds a scheme only when missing", () => {
    expect(withScheme(host)).toBe(`http://${host}`);
    expect(withScheme(`https://${host}`)).toBe(`https://${host}`);
  });
});

describe("buildCommands", () => {
  it("lists every page but administration for ordinary accounts", () => {
    const labels = buildCommands("").map((c) => c.label);
    expect(labels).toContain("Insights");
    expect(labels).not.toContain("Administration");
    expect(buildCommands("", { isAdmin: true }).map((c) => c.label)).toContain(
      "Administration",
    );
  });
  it("ranks prefix matches first and drops non-matches", () => {
    const labels = buildCommands("in").map((c) => c.label);
    expect(labels[0]).toBe("Search your graph for “in”");
    expect(labels[1]).toBe("Insights");
    expect(labels).not.toContain("Queue");
  });
  it("matches keywords and subsequences", () => {
    expect(
      buildCommands("api").some((c) => c.label === "Account security"),
    ).toBe(true);
    expect(buildCommands("bkm").some((c) => c.label === "Bookmarks")).toBe(
      true,
    );
  });
  it("offers inspect and crawl actions for an onion address", () => {
    const [first, second] = buildCommands(host);
    expect(first).toMatchObject({ kind: "inspect", detail: `http://${host}` });
    expect(second).toMatchObject({ kind: "crawl", detail: `http://${host}` });
  });
});

describe("createSequence", () => {
  it("opens a page after g and a key within the timeout", () => {
    let t = 0;
    const seq = createSequence({ now: () => t });
    expect(seq.feed("g")).toBe("");
    t = 500;
    expect(seq.feed("i")).toBe("/insights");
    expect(seq.feed("i")).toBe("");
  });
  it("expires and ignores unknown or admin-only keys", () => {
    let t = 0;
    const seq = createSequence({ now: () => t });
    seq.feed("g");
    t = 5000;
    expect(seq.feed("d")).toBe("");
    seq.feed("g");
    expect(seq.feed("a")).toBe("");
    const admin = createSequence({ isAdmin: () => true, now: () => t });
    admin.feed("g");
    expect(admin.feed("a")).toBe("/admin");
  });
});

describe("isTypingTarget", () => {
  const el = (tag, attrs = {}) => ({
    nodeType: 1,
    tagName: tag,
    isContentEditable: false,
    getAttribute: (k) => attrs[k] ?? null,
  });
  it("treats text fields as typing targets", () => {
    expect(isTypingTarget(el("INPUT"))).toBe(true);
    expect(isTypingTarget(el("INPUT", { type: "search" }))).toBe(true);
    expect(isTypingTarget(el("TEXTAREA"))).toBe(true);
  });
  it("lets shortcuts through from buttons and checkboxes", () => {
    expect(isTypingTarget(el("BUTTON"))).toBe(false);
    expect(isTypingTarget(el("INPUT", { type: "checkbox" }))).toBe(false);
    expect(isTypingTarget(null)).toBe(false);
  });
});
