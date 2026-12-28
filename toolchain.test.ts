// @vitest-environment node
import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";

function read(path: string): string {
  return readFileSync(new URL(path, import.meta.url), "utf-8");
}

function moduleVersion(goMod: string, module: string): string {
  const escaped = module.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const match = goMod.match(
    new RegExp(`^\\s*${escaped}\\s+(v\\d+\\.\\d+\\.\\d+)`, "m"),
  );
  if (!match) {
    throw new Error(`${module} is missing from go.mod`);
  }
  return match[1];
}

function compareVersions(a: string, b: string): number {
  const left = a.replace(/^v/, "").split(".").map(Number);
  const right = b.replace(/^v/, "").split(".").map(Number);
  for (let i = 0; i < 3; i += 1) {
    if (left[i] !== right[i]) {
      return left[i] - right[i];
    }
  }
  return 0;
}

describe("toolchain versions", () => {
  it("pins one Go version across go.mod, flake, CI, and Dockerfile", () => {
    expect(read("./backend/go.mod")).toMatch(/^go 1\.27\.5$/m);
    expect(read("./flake.nix")).toContain("github:NixOS/nixpkgs/master");
    expect(read("./.github/workflows/ci.yml")).toContain(
      'go-version: "1.27.5"',
    );
    expect(read("./Dockerfile")).toMatch(
      /FROM golang:1\.27\.5@sha256:[0-9a-f]{64}/,
    );
  });

  it("pins one Node.js and pnpm version across build files", () => {
    const pkg = JSON.parse(read("./package.json")) as {
      packageManager?: string;
      engines?: { node?: string; pnpm?: string };
    };
    expect(pkg.packageManager).toMatch(/^pnpm@\d+\.\d+\.\d+$/);
    const pnpmVersion = (pkg.packageManager ?? "").replace(/^pnpm@/, "");
    expect(pkg.engines).toEqual({ node: "22.24.0", pnpm: pnpmVersion });

    const ci = read("./.github/workflows/ci.yml");
    expect(ci).toContain('node-version: "22.24.0"');
    expect(ci).toContain("uses: pnpm/action-setup@");
    expect(ci).not.toMatch(
      /pnpm\/action-setup@[\s\S]*?\n\s+with:\s*\n\s+version:/,
    );

    const docker = read("./Dockerfile");
    expect(docker).toMatch(/FROM node:22\.24\.0-slim@sha256:[0-9a-f]{64}/);
    expect(docker).toContain(`npm install -g pnpm@${pnpmVersion}`);
    expect(docker).not.toContain("@latest");

    const flake = read("./flake.nix");
    expect(flake).toContain("nodejs_22");
    expect(flake).toContain("pnpm_10");
    expect(flake).toContain(`version = "${pnpmVersion}";`);
  });

  it("uses pnpm only in project scripts", () => {
    const pkg = JSON.parse(read("./package.json")) as {
      scripts?: Record<string, string>;
    };
    for (const [name, script] of Object.entries(pkg.scripts ?? {})) {
      expect(script, `package.json script ${name}`).not.toMatch(/\bnpm run\b/);
    }
    expect(read("./misc/build-binaries.sh")).not.toMatch(/\bnpm run\b/);
    expect(read("./misc/build-binaries.sh")).toMatch(/\bpnpm run build\b/);
  });

  it("requires patched AWS SDK modules", () => {
    const goMod = read("./backend/go.mod");
    expect(
      compareVersions(
        moduleVersion(goMod, "github.com/aws/aws-sdk-go-v2/service/s3"),
        "v1.97.3",
      ),
    ).toBeGreaterThanOrEqual(0);
    expect(
      compareVersions(
        moduleVersion(
          goMod,
          "github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream",
        ),
        "v1.7.8",
      ),
    ).toBeGreaterThanOrEqual(0);
  });
});
