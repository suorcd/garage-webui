// @vitest-environment node
import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";

describe("release metadata", () => {
  it("lists tagged releases in the changelog and matches the package version", () => {
    const pkg = JSON.parse(
      readFileSync(new URL("./package.json", import.meta.url), "utf-8"),
    ) as { version: string };
    const changelog = readFileSync(
      new URL("./CHANGELOG.md", import.meta.url),
      "utf-8",
    );

    const entries = [...changelog.matchAll(/^## \[(\d+\.\d+\.\d+)\] - (\d{4}-\d{2}-\d{2})$/gm)].map(
      (match) => ({ version: match[1], date: match[2] }),
    );
    const versions = entries.map((entry) => entry.version);

    expect(versions).toEqual(
      expect.arrayContaining(["1.2.2", "1.2.1", "1.2.0", "1.1.0"]),
    );
    expect(entries[0]?.version).toBe(pkg.version);
    expect(changelog).toContain(
      `[Unreleased]: https://github.com/suorcd/garage-webui/compare/v${pkg.version}...HEAD`,
    );
    expect(changelog).toContain(
      "[1.2.2]: https://github.com/suorcd/garage-webui/compare/v1.2.1...v1.2.2",
    );
    expect(changelog).toContain(
      "[1.2.1]: https://github.com/suorcd/garage-webui/compare/v1.2.0...v1.2.1",
    );
  });
});
