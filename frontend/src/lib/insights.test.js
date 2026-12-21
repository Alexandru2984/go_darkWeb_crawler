import { describe, expect, it } from "vitest";
import {
  describeSeries,
  labelled,
  niceMax,
  percent,
  shortDay,
  STATUS_LABELS,
} from "./insights.js";

describe("insights helpers", () => {
  it("rounds axis maxima to readable steps", () => {
    expect(niceMax(0)).toBe(1);
    expect(niceMax(-3)).toBe(1);
    expect(niceMax(1)).toBe(1);
    expect(niceMax(7)).toBe(10);
    expect(niceMax(13)).toBe(20);
    expect(niceMax(41)).toBe(50);
    expect(niceMax(500)).toBe(500);
    expect(niceMax(501)).toBe(1000);
  });

  it("computes percentages without dividing by zero", () => {
    expect(percent(1, 3)).toBe(33.3);
    expect(percent(5, 0)).toBe(0);
  });

  it("labels known keys and keeps unknown ones readable", () => {
    expect(
      labelled(
        [
          { key: "completed", count: 2 },
          { key: "mystery", count: 1 },
        ],
        STATUS_LABELS,
      ).map((i) => i.label),
    ).toEqual(["Crawled", "mystery"]);
    expect(labelled(undefined, STATUS_LABELS)).toEqual([]);
  });

  it("formats days in UTC so they never shift", () => {
    expect(shortDay("2026-12-01")).toBe("Dec 1");
    expect(shortDay("not-a-date")).toBe("not-a-date");
  });

  it("summarises a series for assistive technology", () => {
    expect(
      describeSeries([
        { date: "2026-12-01", count: 0 },
        { date: "2026-12-02", count: 4 },
      ]),
    ).toBe("4 new sites in the last 2 days, peaking at 4 on Dec 2");
    expect(describeSeries([{ date: "2026-12-01", count: 0 }])).toBe(
      "No new sites in the last 1 day",
    );
  });
});
