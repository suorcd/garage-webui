// @vitest-environment node
import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";

function read(path: string): string {
  return readFileSync(new URL(path, import.meta.url), "utf-8");
}

function versionOf(range: string): number[] {
  const match = range.match(/(\d+)\.(\d+)\.(\d+)/);
  if (!match) {
    throw new Error(`no version found in ${range}`);
  }
  return match.slice(1).map(Number);
}

function atLeast(range: string, minimum: string): boolean {
  const left = versionOf(range);
  const right = versionOf(minimum);
  for (let i = 0; i < 3; i += 1) {
    if (left[i] !== right[i]) {
      return left[i] > right[i];
    }
  }
  return true;
}

describe("frontend production dependency audit", () => {
  it("requires patched direct versions and removes vulnerable lock entries", () => {
    const pkg = JSON.parse(read("./package.json")) as {
      dependencies?: Record<string, string>;
      devDependencies?: Record<string, string>;
    };
    const deps = pkg.dependencies ?? {};
    const devDeps = pkg.devDependencies ?? {};

    expect(atLeast(deps["react-router-dom"] ?? "", "7.18.3")).toBe(true);
    expect(atLeast(deps["zod"] ?? "", "4.6.6")).toBe(true);
    expect(atLeast(deps["@hookform/resolvers"] ?? "", "7.0.27")).toBe(true);
    expect(atLeast(devDeps["postcss"] ?? "", "8.5.18")).toBe(true);

    const lock = read("./pnpm-lock.yaml");
    for (const vulnerable of [
      "cross-spawn@7.0.3",
      "brace-expansion@2.0.1",
      "glob@10.4.5",
      "minimatch@9.0.5",
      "nanoid@3.3.7",
      "picomatch@2.3.1",
      "postcss@8.4.41",
      "source-map-js@1.2.0",
      "react-router-dom@6.26.0",
      "react-router@6.26.0",
      "zod@3.23.8",
      "micromatch@4.0.7",
      "postcss-selector-parser@6.1.2",
      "yaml@1.10.2",
    ]) {
      expect(lock, `${vulnerable} must not be in the lockfile`).not.toContain(
        vulnerable,
      );
    }
  });
});
