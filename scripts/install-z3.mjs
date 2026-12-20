// Downloads the pinned z3 binary (from the z3-solver wheel on PyPI), verifies
// the wheel and the extracted binary against pinned SHA-256 digests and writes
// it to .tools/z3/z3. See AGENTS.md for why z3 is a pinned binary over stdin.
import { createHash } from "node:crypto";
import { chmodSync, existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { inflateRawSync } from "node:zlib";

export const Z3_VERSION = "4.13.4";
const WHEEL_URL =
  "https://files.pythonhosted.org/packages/03/53/928b21d33618c86b290408883323dbae27c307951385a634498d3507abbd/z3_solver-4.13.4.0-py3-none-manylinux_2_17_x86_64.manylinux2014_x86_64.whl";
const WHEEL_SHA256 = "2fb8a857adf1064f89581c424fd729ee3e8bad95f4ebf0fb4c1210f65b831f37";
const MEMBER = "z3_solver-4.13.4.0.data/data/bin/z3";
const BINARY_SHA256 = "275ba1a7f0db41112c5cc0c0a6f99e702eb3867c282ecfcf16cbdd41c739a65f";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
export const Z3_PATH = path.join(root, ".tools", "z3", "z3");

const sha256 = (buffer) => createHash("sha256").update(buffer).digest("hex");

function extractMember(zip, name) {
  // Locate the end of central directory record.
  let directoryEnd = zip.length - 22;
  while (directoryEnd >= 0 && zip.readUInt32LE(directoryEnd) !== 0x06054b50) directoryEnd--;
  if (directoryEnd < 0) throw new Error("wheel: end of central directory not found");
  const count = zip.readUInt16LE(directoryEnd + 10);
  let position = zip.readUInt32LE(directoryEnd + 16);
  for (let entry = 0; entry < count; entry++) {
    if (zip.readUInt32LE(position) !== 0x02014b50) throw new Error("wheel: bad central directory");
    const method = zip.readUInt16LE(position + 10);
    const compressedSize = zip.readUInt32LE(position + 20);
    const nameLength = zip.readUInt16LE(position + 28);
    const extraLength = zip.readUInt16LE(position + 30);
    const commentLength = zip.readUInt16LE(position + 32);
    const localOffset = zip.readUInt32LE(position + 42);
    const entryName = zip.toString("utf8", position + 46, position + 46 + nameLength);
    if (entryName === name) {
      const localNameLength = zip.readUInt16LE(localOffset + 26);
      const localExtraLength = zip.readUInt16LE(localOffset + 28);
      const start = localOffset + 30 + localNameLength + localExtraLength;
      const data = zip.subarray(start, start + compressedSize);
      if (method === 0) return Buffer.from(data);
      if (method === 8) return inflateRawSync(data);
      throw new Error(`wheel: unsupported compression method ${method}`);
    }
    position += 46 + nameLength + extraLength + commentLength;
  }
  throw new Error(`wheel: member ${name} not found`);
}

export async function installZ3() {
  if (existsSync(Z3_PATH) && sha256(readFileSync(Z3_PATH)) === BINARY_SHA256) return Z3_PATH;
  if (process.platform !== "linux" || process.arch !== "x64") {
    throw new Error(`install-z3: only linux-x64 is pinned (got ${process.platform}-${process.arch})`);
  }
  const response = await fetch(WHEEL_URL);
  if (!response.ok) throw new Error(`install-z3: download failed with HTTP ${response.status}`);
  const wheel = Buffer.from(await response.arrayBuffer());
  const wheelDigest = sha256(wheel);
  if (wheelDigest !== WHEEL_SHA256) {
    throw new Error(`install-z3: wheel sha256 mismatch: expected ${WHEEL_SHA256}, got ${wheelDigest}`);
  }
  const binary = extractMember(wheel, MEMBER);
  const binaryDigest = sha256(binary);
  if (binaryDigest !== BINARY_SHA256) {
    throw new Error(`install-z3: binary sha256 mismatch: expected ${BINARY_SHA256}, got ${binaryDigest}`);
  }
  mkdirSync(path.dirname(Z3_PATH), { recursive: true });
  writeFileSync(Z3_PATH, binary);
  chmodSync(Z3_PATH, 0o755);
  return Z3_PATH;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const installed = await installZ3();
  console.log(`z3 ${Z3_VERSION} installed and verified at ${installed}`);
}
