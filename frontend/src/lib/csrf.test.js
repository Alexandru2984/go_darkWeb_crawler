import { describe, expect, it } from "vitest";
import { csrfHeaders, mayHaveSession, readCookie } from "./csrf.js";

describe("CSRF helpers", () => {
  it("reads and decodes the dedicated cookie", () => {
    expect(readCookie("other=x; os_csrf=abc%20123; final=y", "os_csrf")).toBe(
      "abc 123",
    );
  });

  it("adds the token only to unsafe methods", () => {
    expect(csrfHeaders("GET", "os_csrf=secret")).toEqual({});
    expect(csrfHeaders("POST", "os_csrf=secret")).toEqual({
      "X-CSRF-Token": "secret",
    });
  });

  it("only expects a session when the paired cookie exists", () => {
    expect(mayHaveSession("")).toBe(false);
    expect(mayHaveSession("theme=dark; os_csrf_old=x")).toBe(false);
    expect(mayHaveSession("theme=dark; os_csrf=abc")).toBe(true);
  });
});
