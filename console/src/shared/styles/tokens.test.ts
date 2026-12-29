// @vitest-environment node
import { mkdtempSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { build } from "vite";
import { afterAll, beforeAll, describe, expect, it } from "vitest";

// The registry serves the built bundle, so this checks a real build. It goes
// to a fresh temporary directory, never internal/console/dist, because
// emptyOutDir would delete what the registry embeds.
const consoleDir = fileURLToPath(new URL("../../../", import.meta.url));
const componentsDir = join(consoleDir, "src/shared/components");

const fonts = [
  ["funnel-display", "300"],
  ["funnel-display", "400"],
  ["funnel-sans", "400"],
  ["funnel-sans", "500"],
  ["funnel-sans", "600"],
  ["geist-mono", "400"],
  ["geist-mono", "500"],
].flatMap(([family, w]) => ["latin", "latin-ext"].map((s) => `${family}-${s}-${w}-normal`));

// Utilities that read a --color-*, --radius-* or --shadow-* token. Tailwind
// emits nothing for one whose token is missing, and jsdom never applies the
// CSS, so a missing rule in the build is the only place that shows.
const tokenUtility =
  /^(bg|text|border(-[xytrblse])?|ring|ring-offset|inset-ring|outline|divide(-[xy])?|fill|stroke|shadow|rounded(-[a-z]+)?|accent|caret|decoration)(-|$)/;

function componentClasses(): string[] {
  const files = readdirSync(componentsDir, { recursive: true, encoding: "utf8" }).filter(
    (f) => f.endsWith(".tsx") && !f.endsWith(".test.tsx"),
  );
  const classes = new Set<string>();
  for (const file of files) {
    const source = readFileSync(join(componentsDir, file), "utf8");
    for (const [, literal = ""] of source.matchAll(/["`]([^"`]*)["`]/g)) {
      for (const word of literal.split(/\s+/)) {
        const utility = word.split(":").at(-1) ?? "";
        if (!/[${}]/.test(word) && tokenUtility.test(utility)) classes.add(word);
      }
    }
  }
  return [...classes].sort();
}

// Tailwind emits an arbitrary-value class whatever its brackets hold, so a
// rule for shadow-[…var(--color-acent)] proves nothing. Every token variable a
// component reads must be defined instead. Other prefixes, like React Aria's
// --trigger-width, aren't tokens.
function componentTokenVariables(): string[] {
  const files = readdirSync(componentsDir, { recursive: true, encoding: "utf8" }).filter(
    (f) => f.endsWith(".tsx") && !f.endsWith(".test.tsx"),
  );
  const names = new Set<string>();
  for (const file of files) {
    const source = readFileSync(join(componentsDir, file), "utf8");
    for (const [, name = ""] of source.matchAll(/\((--(?:color|radius|shadow)-[\w-]+)\)/g)) {
      names.add(name);
    }
  }
  return [...names].sort();
}

function selector(className: string): string {
  return `.${className.replace(/[^a-zA-Z0-9_-]/g, "\\$&")}`;
}

// A plain substring would let .text-ink match inside .text-ink-muted, so the
// selector must end where the class name does.
function hasRule(css: string, className: string): boolean {
  const sel = selector(className);
  for (let i = css.indexOf(sel); i !== -1; i = css.indexOf(sel, i + 1)) {
    if (!/[\w\\-]/.test(css[i + sel.length] ?? "")) return true;
  }
  return false;
}

describe("the built bundle", () => {
  let outDir: string;
  let assets: string[];
  let css: string;

  beforeAll(async () => {
    outDir = mkdtempSync(join(tmpdir(), "auro-console-"));
    await build({
      root: consoleDir,
      configFile: join(consoleDir, "vite.config.ts"),
      logLevel: "silent",
      build: { outDir, emptyOutDir: true },
    });
    assets = readdirSync(join(outDir, "assets"));
    css = assets
      .filter((f) => f.endsWith(".css"))
      .map((f) => readFileSync(join(outDir, "assets", f), "utf8"))
      .join("\n");
  }, 120_000);

  afterAll(() => {
    rmSync(outDir, { recursive: true, force: true });
  });

  it.each(fonts)("carries %s.woff2", (font) => {
    expect(assets.some((f) => f.startsWith(`${font}-`) && f.endsWith(".woff2"))).toBe(true);
  });

  it("points no CSS outside its own origin", () => {
    const external = /(url\(\s*["']?|@import\s+(url\(\s*)?["']?)(https?:)?\/\//gi;
    expect(css.match(external)).toBeNull();
  });

  it("has a rule for every token class the primitives use", () => {
    const classes = componentClasses();
    expect(classes.length).toBeGreaterThan(0);
    expect(classes.filter((c) => !hasRule(css, c))).toEqual([]);
  });

  it("defines every token variable the primitives read", () => {
    const names = componentTokenVariables();
    expect(names).toEqual(expect.arrayContaining(["--color-accent", "--shadow-md"]));
    expect(names.filter((n) => !css.includes(`${n}:`))).toEqual([]);
  });

  it("reads --shadow-md in the popover, so a change to the token applies", () => {
    expect(css).toMatch(/--tw-shadow:\s*var\(--shadow-md\)/);
  });

  it.each([
    "bg-accent-soft",
    "text-accent-text",
    "bg-danger-soft",
    "text-danger-text",
    "bg-surface-2",
    "text-ink-muted",
    "data-focus-visible:ring-focus",
  ])("has a rule for %s, which the spec names", (className) => {
    expect(hasRule(css, className)).toBe(true);
  });

  // The look before Auro First Light. Only the console's own stylesheet.
  it("has nothing left of the purple look", () => {
    const own = assets
      .filter((f) => f.endsWith(".css") && f.startsWith("index-"))
      .map((f) => readFileSync(join(outDir, "assets", f), "utf8"))
      .join("\n");
    expect(own).toContain("--color-teal-600");
    expect(own.match(/violet|aurora|#6c12ba|#732cbf|dm-mono/gi)).toBeNull();
  });

  // Only the console's own stylesheet. Astryx's is a separate file, and has tokens by these names.
  it("drops the old success and warning tokens", () => {
    const own = assets
      .filter((f) => f.endsWith(".css") && f.startsWith("index-"))
      .map((f) => readFileSync(join(outDir, "assets", f), "utf8"))
      .join("\n");
    expect(own).toContain("--color-accent");
    expect(own).not.toMatch(/--color-(success|warning)/);
  });
});
