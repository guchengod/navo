import { describe, expect, it } from "vitest";
import {
  buildLocator,
  clamp01,
  initialOffset,
  initialPage,
  overallPercent,
  pagePercent,
  parseLocatorOffset,
  parseLocatorPage,
  scrollFraction,
} from "./booksProgress";

describe("scrollFraction", () => {
  it("maps scroll position onto 0..1", () => {
    expect(scrollFraction(0, 1000, 200)).toBe(0);
    expect(scrollFraction(400, 1000, 200)).toBe(0.5);
    expect(scrollFraction(800, 1000, 200)).toBe(1);
  });
  it("clamps overscroll and degenerate containers", () => {
    expect(scrollFraction(9999, 1000, 200)).toBe(1);
    expect(scrollFraction(-50, 1000, 200)).toBe(0);
    expect(scrollFraction(10, 200, 200)).toBe(0);
  });
});

describe("overallPercent", () => {
  it("folds the intra-chapter offset into the whole book", () => {
    expect(overallPercent(0, 84, 0)).toBe(0);
    expect(overallPercent(0, 4, 0.5)).toBeCloseTo(12.5);
    expect(overallPercent(1, 4, 0)).toBeCloseTo(25);
    expect(overallPercent(3, 4, 1)).toBe(100);
  });
  it("clamps out-of-range input", () => {
    expect(overallPercent(99, 4, 2)).toBe(100);
    expect(overallPercent(-1, 4, -1)).toBe(0);
    expect(overallPercent(0, 0, 0.25)).toBeCloseTo(25);
  });
});

describe("pagePercent", () => {
  it("counts the current page as viewed", () => {
    expect(pagePercent(0, 10)).toBeCloseTo(10);
    expect(pagePercent(9, 10)).toBe(100);
    expect(pagePercent(0, 0)).toBe(0);
  });
});

describe("locators", () => {
  it("round-trips epub offsets", () => {
    const loc = buildLocator("epub", 6, 0, 0.4321);
    expect(loc).toBe("chapter:6@0.4321");
    expect(parseLocatorOffset(loc)).toBeCloseTo(0.4321);
  });
  it("round-trips txt and cbz locators", () => {
    expect(parseLocatorOffset(buildLocator("txt", 0, 0, 0.5))).toBeCloseTo(0.5);
    expect(parseLocatorPage(buildLocator("cbz", 0, 17, 0))).toBe(17);
  });
  it("round-trips pdf page locators", () => {
    const loc = buildLocator("pdf", 12, 0, 0.5);
    expect(loc).toBe("page:12@0.5");
    expect(parseLocatorPage(loc)).toBe(12);
    expect(parseLocatorOffset(loc)).toBeCloseTo(0.5);
  });
  it("returns null for legacy locators without an offset/page", () => {
    expect(parseLocatorOffset("chapter:6")).toBeNull();
    expect(parseLocatorPage("chapter:6")).toBeNull();
    expect(parseLocatorOffset(undefined)).toBeNull();
  });
});

describe("initialOffset / initialPage", () => {
  it("prefers the explicit offset field, then the locator", () => {
    expect(initialOffset({ offset: 0.25, locator: "chapter:1@0.9", percent: 50 }, 10)).toBeCloseTo(0.25);
    expect(initialOffset({ locator: "chapter:1@0.9", percent: 50 }, 10)).toBeCloseTo(0.9);
  });
  it("infers the legacy chapter-granular percent", () => {
    expect(initialOffset({ percent: 100, chapter: 6, locator: "chapter:6" }, 7)).toBe(1);
    expect(initialOffset({ percent: 0, chapter: 0, locator: "chapter:0" }, 84)).toBe(0);
  });
  it("restores the CBZ page from the locator before the chapter field", () => {
    expect(initialPage({ chapter: 0, locator: "page:42" })).toBe(42);
    expect(initialPage({ chapter: 3 })).toBe(3);
    expect(initialPage(undefined)).toBe(0);
  });
});

describe("clamp01", () => {
  it("tolerates missing values", () => {
    expect(clamp01(undefined)).toBe(0);
    expect(clamp01(Number.NaN)).toBe(0);
    expect(clamp01(2)).toBe(1);
  });
});
