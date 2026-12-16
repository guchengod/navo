import { describe, it, expect } from "vitest";
import * as fs from "node:fs";
import * as path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const SRC_DIR = path.resolve(__dirname, "..");

function walk(dir: string, out: string[] = []): string[] {
  for (const name of fs.readdirSync(dir)) {
    const full = path.join(dir, name);
    const stat = fs.statSync(full);
    if (stat.isDirectory()) {
      if (name === "__tests__" || name === "locales") continue;
      walk(full, out);
    } else if (/\.(vue|ts|css)$/.test(name) && !/\.(spec|test)\.ts$/.test(name)) {
      out.push(full);
    }
  }
  return out;
}

const FILES = walk(SRC_DIR);

function stripMainTokens(css: string): string {
  return css
    .replace(/@theme\s*\{[\s\S]*?\n\}/g, "")
    .replace(/:root\[data-theme="dark"\]\s*\{[\s\S]*?\n\}/g, "")
    .replace(/:root \{\n  --color-ref-[\s\S]*?\n\}/g, "");
}

describe("design system & accessibility invariants", () => {
  it("uses design tokens instead of raw color literals in components and styles", () => {
    const offenders: string[] = [];
    for (const file of FILES) {
      if (file.endsWith("designTokens.ts")) continue;
      let text = fs.readFileSync(file, "utf8");
      if (file.endsWith("main.css")) text = stripMainTokens(text);
      const matches = text.match(/#[0-9a-fA-F]{3,8}\b|rgba?\(/g);
      if (matches) offenders.push(`${path.relative(SRC_DIR, file)}: ${matches.slice(0, 5).join(", ")}`);
    }
    expect(offenders).toEqual([]);
  });

  it("uses semantic theme tokens instead of dark:, gray-*, white/black utilities or arbitrary px classes", () => {
    const offenders: string[] = [];
    for (const file of FILES) {
      if (!/\.(vue|css)$/.test(file)) continue;
      const text = fs.readFileSync(file, "utf8");
      const checks: Array<[RegExp, string]> = [
        [/\bdark:[a-z-]/g, "dark variant"],
        [/-(?:gray)-\d+/g, "gray utility"],
        [/(?:bg|text|border|ring|from|via|to|fill|stroke)-(?:white|black)(?:\/\d+)?/g, "raw white/black utility"],
        [/\[-?\d+(?:\.\d+)?px\]/g, "arbitrary px value"],
      ];
      for (const [re, label] of checks) {
        const m = text.match(re);
        if (m) offenders.push(`${path.relative(SRC_DIR, file)}: ${label} (${m.slice(0, 3).join(", ")})`);
      }
    }
    expect(offenders).toEqual([]);
  });

  it("keeps every image lazy-loaded with alt text and every input labelled", () => {
    const imgIssues: string[] = [];
    const inputIssues: string[] = [];
    for (const file of FILES.filter((f) => f.endsWith(".vue"))) {
      const text = fs.readFileSync(file, "utf8");
      for (const m of text.matchAll(/<img\b[^>]*>/g)) {
        const tag = m[0];
        if (!/\balt=/.test(tag) && !/:alt=/.test(tag)) imgIssues.push(`${path.basename(file)}: missing alt`);
        if (!/loading="lazy"/.test(tag)) imgIssues.push(`${path.basename(file)}: missing lazy`);
      }
      for (const m of text.matchAll(/<input\b[^>]*>/g)) {
        const tag = m[0];
        if (!/aria-label=|:aria-label=|\bid=|:id=/.test(tag)) inputIssues.push(`${path.basename(file)}: ${tag.slice(0, 60)}`);
      }
    }
    expect(imgIssues).toEqual([]);
    expect(inputIssues).toEqual([]);
  });

  it("keeps heading levels bounded and theme infrastructure present", () => {
    for (const file of FILES.filter((f) => f.endsWith(".vue"))) {
      const text = fs.readFileSync(file, "utf8");
      expect(text, `${path.basename(file)} contains h5`).not.toMatch(/<h5[\s>]/);
      expect(text, `${path.basename(file)} contains h6`).not.toMatch(/<h6[\s>]/);
    }
    const css = fs.readFileSync(path.join(SRC_DIR, "assets/main.css"), "utf8");
    expect(css).toContain('@custom-variant dark');
    expect(css).toContain(':root[data-theme="dark"]');
    expect(css).toContain("--color-surface:");
  });
});
