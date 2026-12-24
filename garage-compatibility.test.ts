// @vitest-environment node
import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";

function read(path: string): string {
  return readFileSync(new URL(path, import.meta.url), "utf-8");
}

describe("Garage 2.6 compatibility docs", () => {
  it("lists Garage 2.6.0 in the README, Compose files, and compatibility matrix", () => {
    expect(read("./README.md")).toContain(
      "supports Garage 2.4.1, 2.5.0, and 2.6.0",
    );
    expect(read("./README.md")).toContain("image: dxflrs/garage:v2.6.0");
    expect(read("./docker-compose.yml")).toContain("image: dxflrs/garage:v2.6.0");

    const matrix = read("./misc/GARAGE-COMPATIBILITY.md");
    expect(matrix).toContain(
      "Source: the Garage 2.4.1, 2.5.0, and 2.6.0 admin API source files.",
    );
    expect(matrix).toContain("| Capability | Garage 2.4.1 | Garage 2.5.0 | Garage 2.6.0 |");
    expect(matrix).toContain("The Compose stack runs Garage 2.6.0.");
    expect(matrix).toContain(
      "No admin API route used by the UI was deprecated in 2.5.0 or 2.6.0.",
    );
  });
});
