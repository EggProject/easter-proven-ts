// Downloads the pinned golangci-lint release for linux-x64, verifies the
// archive against its pinned SHA-256 digest (published by the release in
// golangci-lint-2.16.0-checksums.txt) and writes the binary to
// .tools/golangci-lint/golangci-lint.
import { createHash } from "node:crypto";
import { chmodSync, existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { gunzipSync } from "node:zlib";

export const GOLANGCI_LINT_VERSION = "2.16.0";
const ARCHIVE_URL = `https://github.com/golangci/golangci-lint/releases/download/v${GOLANGCI_LINT_VERSION}/golangci-lint-${GOLANGCI_LINT_VERSION}-linux-amd64.tar.gz`;
const ARCHIVE_SHA256 = "9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758";
const MEMBER = `golangci-lint-${GOLANGCI_LINT_VERSION}-linux-amd64/golangci-lint`;

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
export const GOLANGCI_LINT_PATH = path.join(root, ".tools", "golangci-lint", "golangci-lint");
const STAMP_PATH = `${GOLANGCI_LINT_PATH}.sha256`;

const sha256 = (buffer) => createHash("sha256").update(buffer).digest("hex");

function extractMember(archive, name) {
  for (let offset = 0; offset + 512 <= archive.length; ) {
    const header = archive.subarray(offset, offset + 512);
    const memberName = header.toString("utf8", 0, 100).replace(/\0.*$/s, "");
    if (memberName === "") break;
    const size = Number.parseInt(header.toString("utf8", 124, 136).replace(/\0.*$/s, "").trim(), 8);
    const start = offset + 512;
    if (memberName === name) return Buffer.from(archive.subarray(start, start + size));
    offset = start + Math.ceil(size / 512) * 512;
  }
  throw new Error(`install-golangci-lint: member ${name} not found`);
}

export async function installGolangciLint() {
  if (existsSync(GOLANGCI_LINT_PATH) && existsSync(STAMP_PATH) && readFileSync(STAMP_PATH, "utf8") === sha256(readFileSync(GOLANGCI_LINT_PATH))) {
    return GOLANGCI_LINT_PATH;
  }
  if (process.platform !== "linux" || process.arch !== "x64") {
    throw new Error(`install-golangci-lint: only linux-x64 is pinned (got ${process.platform}-${process.arch})`);
  }
  const response = await fetch(ARCHIVE_URL);
  if (!response.ok) throw new Error(`install-golangci-lint: download failed with HTTP ${response.status}`);
  const archive = Buffer.from(await response.arrayBuffer());
  const archiveDigest = sha256(archive);
  if (archiveDigest !== ARCHIVE_SHA256) {
    throw new Error(`install-golangci-lint: archive sha256 mismatch: expected ${ARCHIVE_SHA256}, got ${archiveDigest}`);
  }
  const binary = extractMember(gunzipSync(archive), MEMBER);
  mkdirSync(path.dirname(GOLANGCI_LINT_PATH), { recursive: true });
  writeFileSync(GOLANGCI_LINT_PATH, binary);
  chmodSync(GOLANGCI_LINT_PATH, 0o755);
  writeFileSync(STAMP_PATH, sha256(binary));
  return GOLANGCI_LINT_PATH;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const installed = await installGolangciLint();
  console.log(`golangci-lint ${GOLANGCI_LINT_VERSION} installed and verified at ${installed}`);
}
