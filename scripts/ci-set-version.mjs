#!/usr/bin/env node
import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(__dirname, "..");
const version = String(process.argv[2] || "").trim().replace(/^v/, "");

if (!/^\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.-]+)?$/.test(version)) {
  console.error(`[ci-set-version] invalid version: ${process.argv[2] || "<empty>"}`);
  process.exit(1);
}

const versionFile = path.join(root, "version.go");
const source = fs.readFileSync(versionFile, "utf8");
const updated = source.replace(/(Version\s*=\s*")[^"]*(")/, `$1${version}$2`);
if (updated === source && !source.includes(`"${version}"`)) {
  console.error("[ci-set-version] Version declaration not found in version.go");
  process.exit(1);
}
fs.writeFileSync(versionFile, updated);
console.log(`[ci-set-version] version.go -> ${version}`);

execFileSync(process.execPath, [path.join(__dirname, "sync-version.mjs")], { stdio: "inherit" });
