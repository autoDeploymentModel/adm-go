#!/usr/bin/env node
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { execFileSync } from "node:child_process";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(__dirname, "..");
const binDir = path.join(root, "bin");
const platform = process.platform;
const arch = process.arch;

const triple =
  platform === "win32"
    ? "x86_64-pc-windows-msvc"
    : platform === "darwin"
      ? arch === "arm64" ? "aarch64-apple-darwin" : "x86_64-apple-darwin"
      : arch === "arm64" ? "aarch64-unknown-linux-gnu" : "x86_64-unknown-linux-gnu";

const exeName = platform === "win32" ? "admAgent.exe" : "admAgent";
const target = path.join(binDir, exeName);

const directCandidates = [
  path.join(root, "..", "src-tauri", "binaries", `admAgent-${triple}${exeName.endsWith(".exe") ? ".exe" : ""}`),
  path.join(root, "..", "src-tauri", "binaries", `admAgent-${triple}`),
];

fs.mkdirSync(binDir, { recursive: true });

for (const candidate of directCandidates) {
  if (fs.existsSync(candidate) && fs.statSync(candidate).isFile()) {
    fs.copyFileSync(candidate, target);
    if (platform !== "win32") fs.chmodSync(target, 0o755);
    console.log(`[prepare-agent] copied ${candidate} -> ${target}`);
    process.exit(0);
  }
}

const pattern =
  platform === "win32" ? /_Windows_x86_64\.zip$/ :
    platform === "darwin" ? /_Darwin_arm64\.tar\.gz$/ :
      /_Linux_x86_64\.tar\.gz$/;

// 本地开发时 adm-binaries 与仓库同级；CI 里 checkout 到仓库内的 adm-binaries/。
const archiveDirs = [
  path.join(root, "..", "adm-binaries"),
  path.join(root, "adm-binaries"),
];

for (const archivesDir of archiveDirs) {
  if (!fs.existsSync(archivesDir)) continue;
  const archives = fs.readdirSync(archivesDir).filter((n) => pattern.test(n)).sort();
  if (!archives.length) continue;
  const archive = path.join(archivesDir, archives[archives.length - 1]);
  const tmp = fs.mkdtempSync(path.join(root, ".agent-"));
  try {
    if (archive.endsWith(".zip")) {
      execFileSync("powershell", ["-NoProfile", "-Command", `Expand-Archive -LiteralPath '${archive}' -DestinationPath '${tmp}' -Force`]);
    } else {
      execFileSync("tar", ["-xzf", archive, "-C", tmp]);
    }
    const found = findFile(tmp, exeName);
    if (found) {
      fs.copyFileSync(found, target);
      if (platform !== "win32") fs.chmodSync(target, 0o755);
      console.log(`[prepare-agent] extracted ${archive} -> ${target}`);
      process.exit(0);
    }
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
}

console.error(`[prepare-agent] admAgent binary not found for ${platform}/${arch}`);
process.exit(1);

function findFile(dir, name) {
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      const found = findFile(p, name);
      if (found) return found;
    } else if (entry.name === name) {
      return p;
    }
  }
  return null;
}
