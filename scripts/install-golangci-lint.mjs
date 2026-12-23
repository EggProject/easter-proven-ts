// Downloads the pinned golangci-lint release for this platform (linux-x64 or linux-arm64), verifies the archive against its pinned SHA-256 digest (published by the release in golangci-lint-2.16.0-checksums.txt) and writes the binary to .tools/golangci-lint/golangci-lint.
import { chmod, mkdir, readFile, writeFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import { gunzip } from "node:zlib";
import path from "node:path";
import { promisify } from "node:util";

const GOLANGCI_LINT_VERSION = "2.16.0";
const RELEASE_URL = `https://github.com/golangci/golangci-lint/releases/download/v${GOLANGCI_LINT_VERSION}`;
// The archive of each platform, keyed by the npm name of the platform: its name for the platform and its SHA-256 digest.
const ARCHIVES = new Map([
  [
    "linux-arm64",
    {
      platform: "linux-arm64",
      sha256: "528fd13315d32c624407cbd1f8e0193cbb469c3911ff5c998fbc5a40091e1066",
    },
  ],
  [
    "linux-x64",
    {
      platform: "linux-amd64",
      sha256: "9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758",
    },
  ],
]);
const GOLANGCI_LINT_PATH = path.join(
  import.meta.dirname,
  "..",
  ".tools",
  "golangci-lint",
  "golangci-lint",
);
const STAMP_PATH = `${GOLANGCI_LINT_PATH}.sha256`;
const EXECUTABLE_MODE = 0o755;

/**
 * A pinned archive: its name for the platform and its SHA-256 digest.
 * @typedef {{ readonly platform: string, readonly sha256: string }} PinnedArchive
 */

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
 * The stamp next to an installed binary: the digest of the archive it came from and its own.
 * @param {PinnedArchive} pinned - The archive.
 * @param {Buffer} binary - The binary.
 * @returns {string} The stamp.
 */
const stampOf = (pinned, binary) => `${pinned.sha256} ${sha256(binary)}`;

/**
 * Whether the installed binary is the one this script wrote from the pinned archive.
 * @param {PinnedArchive} pinned - The archive pinned for this platform.
 * @returns {Promise<boolean>} True when it is.
 */
const isInstalled = async (pinned) => {
  try {
    const [binary, stamp] = await Promise.all([
      readFile(GOLANGCI_LINT_PATH),
      readFile(STAMP_PATH, "utf8"),
    ]);
    return stamp === stampOf(pinned, binary);
  } catch {
    return false;
  }
};

/**
 * The archive pinned for this platform.
 * @returns {PinnedArchive} The archive.
 * @throws {Error} When no archive is pinned for this platform.
 */
const pinnedArchive = () => {
  const platform = `${process.platform}-${process.arch}`;
  const pinned = ARCHIVES.get(platform);
  if (!pinned) {
    const known = ARCHIVES.keys().toArray().join(" and ");
    throw new Error(`install-golangci-lint: only ${known} are pinned (got ${platform})`);
  }
  return pinned;
};

/**
 * Downloads the pinned release archive of this platform and returns the binary in it.
 * @param {PinnedArchive} pinned - The archive pinned for this platform.
 * @returns {Promise<Buffer>} The binary.
 * @throws {Error} When the download fails or the digest does not match.
 */
const downloadBinary = async (pinned) => {
  const directory = `golangci-lint-${GOLANGCI_LINT_VERSION}-${pinned.platform}`;
  const response = await fetch(`${RELEASE_URL}/${directory}.tar.gz`);
  if (!response.ok) {
    throw new Error(`install-golangci-lint: download failed with HTTP ${response.status}`);
  }
  const archive = Buffer.from(await response.arrayBuffer());
  const archiveDigest = sha256(archive);
  if (archiveDigest !== pinned.sha256) {
    throw new Error(
      `install-golangci-lint: archive sha256 mismatch: expected ${pinned.sha256}, got ${archiveDigest}`,
    );
  }
  return extractMember(await decompress(archive), `${directory}/golangci-lint`);
};

/**
 * Installs the pinned golangci-lint unless it is installed already.
 * @returns {Promise<string>} The path of the binary.
 * @throws {Error} On a platform without a pinned archive, or when the download fails or does not verify.
 */
const installGolangciLint = async () => {
  const pinned = pinnedArchive();
  if (await isInstalled(pinned)) {
    return GOLANGCI_LINT_PATH;
  }
  const binary = await downloadBinary(pinned);
  await mkdir(path.dirname(GOLANGCI_LINT_PATH), { recursive: true });
  await writeFile(GOLANGCI_LINT_PATH, binary);
  await chmod(GOLANGCI_LINT_PATH, EXECUTABLE_MODE);
  await writeFile(STAMP_PATH, stampOf(pinned, binary));
  return GOLANGCI_LINT_PATH;
};

const [, script] = process.argv;
if (script === import.meta.filename) {
  const installed = await installGolangciLint();
  console.log(`golangci-lint ${GOLANGCI_LINT_VERSION} installed and verified at ${installed}`);
}

export { GOLANGCI_LINT_PATH, GOLANGCI_LINT_VERSION, installGolangciLint };
