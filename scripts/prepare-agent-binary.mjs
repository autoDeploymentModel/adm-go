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
const exeSuffix = exeName.endsWith(".exe") ? ".exe" : "";
const target = path.join(binDir, exeName);

// 候选来源按 mtime 取最新：本地 admAgent 编译产物 > Tauri 已解压的 sidecar > adm-binaries 压缩包。
// 不能固定优先 ../src-tauri/binaries：那是 Tauri 构建时才刷新的旧副本，adm-go 单独构建时会拿到过期版本。
const directCandidates = [
  path.join(root, "..", "admAgent", exeName),
  path.join(root, "..", "src-tauri", "binaries", `admAgent-${triple}${exeSuffix}`),
  path.join(root, "..", "src-tauri", "binaries", `admAgent-${triple}`),
];

const pattern =
  platform === "win32" ? /^admAgent_(.+)_Windows_x86_64\.zip$/ :
    platform === "darwin" ? /^admAgent_(.+)_Darwin_arm64\.tar\.gz$/ :
      /^admAgent_(.+)_Linux_x86_64\.tar\.gz$/;

// 本地开发时 adm-binaries 与仓库同级；CI 里 checkout 到仓库内的 adm-binaries/。
const archiveDirs = [
  path.join(root, "..", "adm-binaries"),
  path.join(root, "adm-binaries"),
];

function rel(p) {
  return path.relative(root, p);
}

// Windows 自带 bsdtar 同时支持 zip / tar.gz；CI 的 bash 步骤里 `tar` 会解析到 Git
// 自带的 GNU tar，它把 "D:\a\..." 的盘符当成远端主机名（Cannot connect to D: resolve failed）。
// 因此 Windows 固定用 System32\tar.exe，不依赖 PATH 顺序。
function tarCommand() {
  if (platform !== "win32") return "tar";
  const systemTar = path.join(process.env.SystemRoot || "C:\\Windows", "System32", "tar.exe");
  return fs.existsSync(systemTar) ? systemTar : "tar";
}

function compareVersion(a, b) {
  const pa = a.split(/[.-]/);
  const pb = b.split(/[.-]/);
  for (let i = 0; i < Math.max(pa.length, pb.length); i++) {
    const x = pa[i] ?? "";
    const y = pb[i] ?? "";
    const nx = Number(x);
    const ny = Number(y);
    if (!Number.isNaN(nx) && !Number.isNaN(ny)) {
      if (nx !== ny) return nx - ny;
    } else if (x !== y) {
      return x < y ? -1 : 1;
    }
  }
  return 0;
}

function pickNewestArchive() {
  let best = null;
  for (const dir of archiveDirs) {
    if (!fs.existsSync(dir)) continue;
    for (const name of fs.readdirSync(dir)) {
      const m = name.match(pattern);
      if (!m) continue;
      const full = path.join(dir, name);
      const mtime = fs.statSync(full).mtimeMs;
      // git checkout 会把目录内文件 mtime 刷成同一时刻，同 mtime 时按版本号兜底
      if (
        !best ||
        mtime > best.mtime ||
        (mtime === best.mtime && compareVersion(m[1], best.version) > 0)
      ) {
        best = { kind: "archive", path: full, version: m[1], mtime };
      }
    }
  }
  return best;
}

function collectCandidates() {
  const candidates = [];
  for (const p of directCandidates) {
    if (!fs.existsSync(p) || !fs.statSync(p).isFile()) continue;
    candidates.push({ kind: "file", path: p, mtime: fs.statSync(p).mtimeMs });
  }
  const archive = pickNewestArchive();
  if (archive) candidates.push(archive);
  return candidates.sort((a, b) => b.mtime - a.mtime);
}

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

function copyBinary(src) {
  fs.mkdirSync(binDir, { recursive: true });
  fs.copyFileSync(src, target);
  if (platform !== "win32") fs.chmodSync(target, 0o755);
}

function copyFromArchive(archive) {
  const tmp = fs.mkdtempSync(path.join(root, ".agent-"));
  try {
    // 不用 PowerShell 的 Expand-Archive：PSModulePath 若混入 PowerShell 7 的 Archive 模块，
    // Windows PowerShell 5.1 会报 ExtractToDirectory 无 3 参数重载且仍以 0 退出，解压静默失败。
    // Windows 10+ 自带 bsdtar，zip / tar.gz 均可解；macOS 系统 tar 解 tar.gz 天然保留执行位。
    execFileSync(tarCommand(), ["-xf", archive.path, "-C", tmp]);
    const found = findFile(tmp, exeName);
    if (!found) {
      console.error(`[prepare-agent] ${rel(archive.path)} 中未找到 ${exeName}`);
      process.exit(1);
    }
    copyBinary(found);
    console.log(`[prepare-agent] extracted ${rel(archive.path)} (v${archive.version}) -> ${rel(target)}`);
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
}

const candidates = collectCandidates();
if (!candidates.length) {
  console.error(`[prepare-agent] admAgent binary not found for ${platform}/${arch}`);
  console.error("[prepare-agent] 本地编译 admAgent（build.ps1 / build.sh）会自动生成 admAgent 可执行文件并写入 adm-binaries/；");
  console.error("[prepare-agent] 也可从 https://github.com/autoDeploymentModel/adm-binaries 克隆到 adm-binaries/");
  process.exit(1);
}

const chosen = candidates[0];
if (chosen.kind === "file") {
  copyBinary(chosen.path);
  console.log(`[prepare-agent] copied ${rel(chosen.path)} -> ${rel(target)}`);
} else {
  copyFromArchive(chosen);
}
