// @vitest-environment node
import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";

function readPatterns(path: string): Set<string> {
  return new Set(
    readFileSync(new URL(path, import.meta.url), "utf-8")
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter((line) => line !== "" && !line.startsWith("#")),
  );
}

describe(".dockerignore", () => {
  it("excludes generated and local development paths from the build context", () => {
    const patterns = readPatterns("./.dockerignore");
    const required = [
      ".dev/",
      ".direnv/",
      "backend/tmp/",
      "coverage/",
      "result",
      "result-*",
      "data/",
      "meta/",
      "garage.toml",
      "dev/",
      "logs",
      "*.log",
      "dist-ssr",
      "*.local",
      ".vscode/",
      ".idea",
      ".DS_Store",
      "docker-compose.*.yml",
    ];

    expect(required.filter((pattern) => !patterns.has(pattern))).toEqual([]);
  });
});
