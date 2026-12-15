/**
 * Real reading-position math for the books reader.
 *
 * A scrollable chapter reports an intra-chapter fraction (`offset`, 0..1 =
 * scrollTop / maxScroll). The whole-book percent folds that in:
 *   percent = (chapterIndex + offset) / chapterCount * 100
 * so finishing half of chapter 7 of 84 reads as ~7.7%, not a whole chapter
 * step. CBZ pages are discrete images, so a viewed page counts in full.
 */

export function clamp01(v: number | undefined | null): number {
  if (v === undefined || v === null || Number.isNaN(v)) return 0;
  return Math.min(1, Math.max(0, v));
}

/** Fraction of a scroll container already scrolled past its top edge. */
export function scrollFraction(scrollTop: number, scrollHeight: number, clientHeight: number): number {
  const max = scrollHeight - clientHeight;
  if (!(max > 0)) return 0;
  return clamp01(scrollTop / max);
}

/** Whole-book percent for a chaptered book at intra-chapter `offset`. */
export function overallPercent(index: number, total: number, offset: number): number {
  if (!(total > 0)) return clamp01(offset) * 100;
  const i = Math.min(Math.max(index, 0), total - 1);
  return Math.min(100, Math.max(0, ((i + clamp01(offset)) / total) * 100));
}

/** Whole-book percent for a paged book; the current page counts as viewed. */
export function pagePercent(page: number, total: number): number {
  if (!(total > 0)) return 0;
  const p = Math.min(Math.max(page, 0), total - 1);
  return ((p + 1) / total) * 100;
}

function round4(v: number): string {
  return String(Math.round(clamp01(v) * 10000) / 10000);
}

/** Encode a position as the opaque locator stored next to the progress. */
export function buildLocator(format: string, chapter: number, page: number, offset: number): string {
  if (format === "cbz") return `page:${page}`;
  if (format === "pdf") return `page:${chapter}@${round4(offset)}`;
  if (format === "txt") return `txt:${round4(offset)}`;
  return `chapter:${chapter}@${round4(offset)}`;
}

/** Extract the intra-chapter fraction embedded in a locator, if present. */
export function parseLocatorOffset(locator?: string | null): number | null {
  if (!locator) return null;
  const m =
    locator.match(/@(\d*\.?\d+)$/)?.[1] ?? locator.match(/^txt:(\d*\.?\d+)$/)?.[1];
  return m === undefined ? null : clamp01(Number.parseFloat(m));
}

/** Extract the page index from a CBZ locator (`page:N`), if present. */
export function parseLocatorPage(locator?: string | null): number | null {
  if (!locator) return null;
  const m = locator.match(/^page:(\d+)(?:@\d*\.?\d+)?$/)?.[1];
  return m === undefined ? null : Number.parseInt(m, 10);
}

interface ProgressLike {
  offset?: number;
  percent?: number;
  chapter?: number;
  locator?: string;
}

/**
 * Starting intra-chapter offset for a saved progress. New saves carry an
 * explicit offset (or embed one in the locator). Legacy saves only stored a
 * chapter-granular percent, so the fraction is inferred from it to keep the
 * displayed percent continuous across the upgrade.
 */
export function initialOffset(progress: ProgressLike | undefined | null, total = 1): number {
  if (!progress) return 0;
  if (progress.offset !== undefined && progress.offset !== null) return clamp01(progress.offset);
  const fromLocator = parseLocatorOffset(progress.locator);
  if (fromLocator !== null) return fromLocator;
  if (progress.percent !== undefined && total > 0) {
    return clamp01((progress.percent / 100) * total - (progress.chapter ?? 0));
  }
  return 0;
}

/** Starting CBZ page: the locator is authoritative, chapter is the fallback. */
export function initialPage(progress: ProgressLike | undefined | null): number {
  const fromLocator = parseLocatorPage(progress?.locator);
  if (fromLocator !== null) return fromLocator;
  return Math.max(0, progress?.chapter ?? 0);
}
