import { execFileSync, spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const desktopDir = path.resolve(__dirname, "..");
const repoRoot = path.resolve(desktopDir, "..");
const binariesDir = path.join(desktopDir, "src-tauri", "binaries");

function parseArgs(argv) {
  const opts = { target: "", skipUi: false, help: false };
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    if (arg === "--help" || arg === "-h") {
      opts.help = true;
    } else if (arg === "--skip-ui") {
      opts.skipUi = true;
    } else if (arg === "--target" && argv[i + 1]) {
      opts.target = argv[++i];
    } else if (arg.startsWith("--target=")) {
      opts.target = arg.slice("--target=".length);
    }
  }
  return opts;
}

function detectTargetTriple() {
  if (process.env.TAURI_ENV_TARGET_TRIPLE) {
    return process.env.TAURI_ENV_TARGET_TRIPLE;
  }
  try {
    const out = execFileSync("rustc", ["-vV"], { encoding: "utf8" });
    const match = out.match(/^host:\s*(.+)$/m);
    if (match) return match[1].trim();
  } catch {
    // Fallback below when rustc is not installed locally.
  }
  const archMap = { x64: "x86_64", arm64: "aarch64" };
  const arch = archMap[process.arch] ?? process.arch;
  if (process.platform === "win32") return `${arch}-pc-windows-msvc`;
  if (process.platform === "darwin") return `${arch}-apple-darwin`;
  return `${arch}-unknown-linux-gnu`;
}

function tripleToGoEnv(triple) {
  const goEnv = { CGO_ENABLED: "0" };
  if (triple.includes("windows")) goEnv.GOOS = "windows";
  else if (triple.includes("apple-darwin")) goEnv.GOOS = "darwin";
  else goEnv.GOOS = "linux";

  if (triple.startsWith("x86_64")) goEnv.GOARCH = "amd64";
  else if (triple.startsWith("aarch64")) goEnv.GOARCH = "arm64";
  else throw new Error(`Unsupported target triple for Go sidecar: ${triple}`);

  if (goEnv.GOOS === "windows") {
    goEnv.GOEXPERIMENT = "nodwarf5";
  }
  return goEnv;
}

function run(cmd, args, cwd, env = process.env) {
  const executable = process.platform === "win32" && cmd === "npm" ? "npm.cmd" : cmd;
  const result = spawnSync(executable, args, { cwd, env, stdio: "inherit" });
  if (result.error) {
    console.error(result.error);
    process.exit(1);
  }
  if (result.status !== 0) {
    process.exit(result.status ?? 1);
  }
}

const opts = parseArgs(process.argv.slice(2));
if (opts.help) {
  console.log("Usage: node scripts/prepare-sidecar.mjs [--target <rust-triple>] [--skip-ui]");
  process.exit(0);
}

const triple = opts.target || detectTargetTriple();
const goEnv = tripleToGoEnv(triple);
const ext = goEnv.GOOS === "windows" ? ".exe" : "";
const outputPath = path.join(binariesDir, `opsnote-${triple}${ext}`);

if (!opts.skipUi) {
  run("npm", ["run", "build"], path.join(repoRoot, "ui"));
}

fs.mkdirSync(binariesDir, { recursive: true });
console.log(`Building Go sidecar for ${triple} -> ${outputPath}`);

const iconIcoPath = path.join(desktopDir, "src-tauri", "icons", "icon.ico");
const sysoPath = path.join(repoRoot, `opsnote_icon_windows_${goEnv.GOARCH}.syso`);
let embeddedIcon = false;

if (goEnv.GOOS === "windows" && fs.existsSync(iconIcoPath)) {
  console.log(`Embedding Windows icon from ${iconIcoPath}`);
  run(
    "go",
    ["run", "github.com/akavel/rsrc@v0.10.2", "-arch", goEnv.GOARCH, "-ico", iconIcoPath, "-o", sysoPath],
    os.tmpdir(),
    { ...process.env, GO111MODULE: "on" },
  );
  embeddedIcon = true;
}

try {
  run("go", ["build", "-trimpath", "-ldflags=-s -w", "-o", outputPath, "."], repoRoot, {
    ...process.env,
    ...goEnv,
  });
} finally {
  if (embeddedIcon) {
    fs.rmSync(sysoPath, { force: true });
  }
}
