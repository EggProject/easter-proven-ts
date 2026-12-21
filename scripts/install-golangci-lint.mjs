// Downloads the pinned golangci-lint release for linux-x64, verifies the archive against its pinned SHA-256 digest (published by the release in golangci-lint-2.16.0-checksums.txt) and writes the binary to .tools/golangci-lint/golangci-lint.
import { chmod, mkdir, readFile, writeFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import { gunzip } from "node:zlib";
import path from "node:path";
import { promisify } from "node:util";

const GOLANGCI_LINT_VERSION = "2.16.0";
const ARCHIVE_URL = `https://github.com/golangci/golangci-lint/releases/download/v${GOLANGCI_LINT_VERSION}/golangci-lint-${GOLANGCI_LINT_VERSION}-linux-amd64.tar.gz`;
const ARCHIVE_SHA256 = "9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758";
const MEMBER = `golangci-lint-${GOLANGCI_LINT_VERSION}-linux-amd64/golangci-lint`;
const GOLANGCI_LINT_PATH = path.join(
  import.meta.dirname,
  "..",
  ".tools",
  "golangci-lint",
  "golangci-lint",
);
const STAMP_PATH = `${GOLANGCI_LINT_PATH}.sha256`;
const EXECUTABLE_MODE = 0o755;

// The layout of a tar archive (POSIX ustar): 512-byte blocks, a header block before the data of each member.
const ARCHIVE_START = 0;
const BLOCK_SIZE = 512;
const NAME_START = 0;
const NAME_END = 100;
const SIZE_START = 124;
const SIZE_END = 136;
const OCTAL_BASE = 8;
const decompress = promisify(gunzip);

/**
 * The SHA-256 digest of bytes, in hexadecimal.
 * @param {Buffer} bytes - The bytes.
 * @returns {string} The digest.
 */
const sha256 = (bytes) => createHash("sha256").update(bytes).digest("hex");

/**
 * A text field of a tar header: the bytes up to the first NUL.
 * @param {Buffer} header - The header block.
 * @param {number} start - The offset of the field.
 * @param {number} end - The offset after the field.
 * @returns {string} The text.
 */
const headerField = (header, start, end) =>
  header.toString("utf8", start, end).replace(/\0.*$/su, "");

/**
 * Yields the name, the offset and the size of the data of every member of a tar archive.
 * @param {Buffer} archive - The archive.
 * @yields {{ name: string, start: number, size: number }} A member.
 * @returns {Generator<{ name: string, start: number, size: number }, void, undefined>} The members.
 */
const tarMembers = function* tarMembers(archive) {
  let offset = ARCHIVE_START;
  while (offset + BLOCK_SIZE <= archive.length) {
    const header = archive.subarray(offset, offset + BLOCK_SIZE);
    const name = headerField(header, NAME_START, NAME_END);
    if (name === "") {
      return;
    }
    const size = Number.parseInt(headerField(header, SIZE_START, SIZE_END).trim(), OCTAL_BASE);
    const start = offset + BLOCK_SIZE;
    yield { name, size, start };
    offset = start + Math.ceil(size / BLOCK_SIZE) * BLOCK_SIZE;
  }
};

/**
 * Extracts one member of a tar archive.
 * @param {Buffer} archive - The archive.
 * @param {string} name - The name of the member.
 * @returns {Buffer} Its data.
 * @throws {Error} When the archive has no such member.
 */
const extractMember = (archive, name) => {
  for (const member of tarMembers(archive)) {
    if (member.name === name) {
      return Buffer.from(archive.subarray(member.start, member.start + member.size));
    }
  }
  throw new Error(`install-golangci-lint: member ${name} not found`);
};

/**
 * Whether the installed binary is the one this script wrote (its digest is stamped next to it).
 * @returns {Promise<boolean>} True when it is.
 */
const isInstalled = async () => {
  try {
    const [binary, stamp] = await Promise.all([
      readFile(GOLANGCI_LINT_PATH),
      readFile(STAMP_PATH, "utf8"),
    ]);
    return stamp === sha256(binary);
  } catch {
    return false;
  }
};

/**
 * Downloads the pinned release archive and returns the binary in it.
 * @returns {Promise<Buffer>} The binary.
 * @throws {Error} When the download fails or the digest does not match.
 */
const downloadBinary = async () => {
  const response = await fetch(ARCHIVE_URL);
  if (!response.ok) {
    throw new Error(`install-golangci-lint: download failed with HTTP ${response.status}`);
  }
  const archive = Buffer.from(await response.arrayBuffer());
  const archiveDigest = sha256(archive);
  if (archiveDigest !== ARCHIVE_SHA256) {
    throw new Error(
      `install-golangci-lint: archive sha256 mismatch: expected ${ARCHIVE_SHA256}, got ${archiveDigest}`,
    );
  }
  return extractMember(await decompress(archive), MEMBER);
};

/**
 * Installs the pinned golangci-lint unless it is installed already.
 * @returns {Promise<string>} The path of the binary.
 * @throws {Error} On a platform other than linux-x64, or when the download fails or does not verify.
 */
const installGolangciLint = async () => {
  if (await isInstalled()) {
    return GOLANGCI_LINT_PATH;
  }
  if (process.platform !== "linux" || process.arch !== "x64") {
    throw new Error(
      `install-golangci-lint: only linux-x64 is pinned (got ${process.platform}-${process.arch})`,
    );
  }
  const binary = await downloadBinary();
  await mkdir(path.dirname(GOLANGCI_LINT_PATH), { recursive: true });
  await writeFile(GOLANGCI_LINT_PATH, binary);
  await chmod(GOLANGCI_LINT_PATH, EXECUTABLE_MODE);
  await writeFile(STAMP_PATH, sha256(binary));
  return GOLANGCI_LINT_PATH;
};

const [, script] = process.argv;
if (script === import.meta.filename) {
  const installed = await installGolangciLint();
  console.log(`golangci-lint ${GOLANGCI_LINT_VERSION} installed and verified at ${installed}`);
}

export { GOLANGCI_LINT_PATH, GOLANGCI_LINT_VERSION, installGolangciLint };
