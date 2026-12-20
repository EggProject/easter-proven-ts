// Downloads the pinned z3 binary (from the z3-solver wheel on PyPI), verifies the wheel and the extracted binary against pinned SHA-256 digests and writes it to .tools/z3/z3. See AGENTS.md for why z3 is a pinned binary over stdin.
import { chmod, mkdir, readFile, writeFile } from "node:fs/promises";
import { createHash } from "node:crypto";
import { inflateRaw } from "node:zlib";
import path from "node:path";
import { promisify } from "node:util";

const Z3_VERSION = "4.13.4";
const WHEEL_URL =
  "https://files.pythonhosted.org/packages/03/53/928b21d33618c86b290408883323dbae27c307951385a634498d3507abbd/z3_solver-4.13.4.0-py3-none-manylinux_2_17_x86_64.manylinux2014_x86_64.whl";
const WHEEL_SHA256 = "2fb8a857adf1064f89581c424fd729ee3e8bad95f4ebf0fb4c1210f65b831f37";
const MEMBER = "z3_solver-4.13.4.0.data/data/bin/z3";
const BINARY_SHA256 = "275ba1a7f0db41112c5cc0c0a6f99e702eb3867c282ecfcf16cbdd41c739a65f";
const Z3_PATH = path.join(import.meta.dirname, "..", ".tools", "z3", "z3");
const EXECUTABLE_MODE = 0o755;

// The layout of a ZIP archive (APPNOTE.TXT): the end of central directory record and the central directory entries.
const END_OF_CENTRAL_DIRECTORY_SIGNATURE = Buffer.from("504b0506", "hex");
const END_OF_CENTRAL_DIRECTORY_SIZE = 22;
const ENTRY_COUNT_OFFSET = 10;
const DIRECTORY_START_OFFSET = 16;
const CENTRAL_ENTRY_SIGNATURE = 0x02_01_4B_50;
const CENTRAL_ENTRY_SIZE = 46;
const METHOD_OFFSET = 10;
const COMPRESSED_SIZE_OFFSET = 20;
const NAME_LENGTH_OFFSET = 28;
const EXTRA_LENGTH_OFFSET = 30;
const COMMENT_LENGTH_OFFSET = 32;
const LOCAL_HEADER_OFFSET = 42;
const LOCAL_HEADER_SIZE = 30;
const LOCAL_NAME_LENGTH_OFFSET = 26;
const LOCAL_EXTRA_LENGTH_OFFSET = 28;
const STORED_METHOD = 0;
const DEFLATED_METHOD = 8;
const NOT_FOUND = -1;
const NO_ENTRY = 0;
const ONE_ENTRY = 1;
const inflate = promisify(inflateRaw);

/**
 * The SHA-256 digest of bytes, in hexadecimal.
 * @param {Buffer} bytes - The bytes.
 * @returns {string} The digest.
 */
const sha256 = (bytes) => createHash("sha256").update(bytes).digest("hex");

/**
 * Finds the end of central directory record of a ZIP archive.
 * @param {Buffer} zip - The archive.
 * @returns {number} Its offset.
 * @throws {Error} When the archive has no such record.
 */
const endOfCentralDirectory = (zip) => {
  const found = zip.lastIndexOf(END_OF_CENTRAL_DIRECTORY_SIGNATURE, zip.length - END_OF_CENTRAL_DIRECTORY_SIZE);
  if (found === NOT_FOUND) {
    throw new Error("wheel: end of central directory not found");
  }
  return found;
};

/**
 * Yields the offset of every central directory entry of a ZIP archive.
 * @param {Buffer} zip - The archive.
 * @yields {number} The offset of an entry.
 * @returns {Generator<number, void, undefined>} The offsets.
 * @throws {Error} When the central directory is malformed.
 */
const centralEntries = function* centralEntries(zip) {
  const directoryEnd = endOfCentralDirectory(zip);
  let remaining = zip.readUInt16LE(directoryEnd + ENTRY_COUNT_OFFSET);
  let position = zip.readUInt32LE(directoryEnd + DIRECTORY_START_OFFSET);
  while (remaining > NO_ENTRY) {
    if (zip.readUInt32LE(position) !== CENTRAL_ENTRY_SIGNATURE) {
      throw new Error("wheel: bad central directory");
    }
    yield position;
    position +=
      CENTRAL_ENTRY_SIZE +
      zip.readUInt16LE(position + NAME_LENGTH_OFFSET) +
      zip.readUInt16LE(position + EXTRA_LENGTH_OFFSET) +
      zip.readUInt16LE(position + COMMENT_LENGTH_OFFSET);
    remaining -= ONE_ENTRY;
  }
};

/**
 * The name of a central directory entry of a ZIP archive.
 * @param {Buffer} zip - The archive.
 * @param {number} entry - The offset of the entry.
 * @returns {string} The name.
 */
const entryName = (zip, entry) => {
  const start = entry + CENTRAL_ENTRY_SIZE;
  return zip.toString("utf8", start, start + zip.readUInt16LE(entry + NAME_LENGTH_OFFSET));
};

/**
 * Decompresses the data of an entry of a ZIP archive.
 * @param {Buffer} zip - The archive.
 * @param {number} entry - The offset of the central directory entry.
 * @returns {Promise<Buffer>} The data.
 * @throws {Error} When the entry uses a compression method other than stored or deflated.
 */
const entryData = async (zip, entry) => {
  const localOffset = zip.readUInt32LE(entry + LOCAL_HEADER_OFFSET);
  const start =
    localOffset +
    LOCAL_HEADER_SIZE +
    zip.readUInt16LE(localOffset + LOCAL_NAME_LENGTH_OFFSET) +
    zip.readUInt16LE(localOffset + LOCAL_EXTRA_LENGTH_OFFSET);
  const data = zip.subarray(start, start + zip.readUInt32LE(entry + COMPRESSED_SIZE_OFFSET));
  const method = zip.readUInt16LE(entry + METHOD_OFFSET);
  if (method === STORED_METHOD) {
    return Buffer.from(data);
  }
  if (method === DEFLATED_METHOD) {
    return inflate(data);
  }
  throw new Error(`wheel: unsupported compression method ${method}`);
};

/**
 * Extracts one member of a ZIP archive.
 * @param {Buffer} zip - The archive.
 * @param {string} name - The name of the member.
 * @returns {Promise<Buffer>} Its data.
 * @throws {Error} When the archive is malformed or has no such member.
 */
const extractMember = async (zip, name) => {
  for (const entry of centralEntries(zip)) {
    if (entryName(zip, entry) === name) {
      return entryData(zip, entry);
    }
  }
  throw new Error(`wheel: member ${name} not found`);
};

/**
 * Whether the installed binary is the pinned one.
 * @returns {Promise<boolean>} True when it is.
 */
const isInstalled = async () => {
  try {
    return sha256(await readFile(Z3_PATH)) === BINARY_SHA256;
  } catch {
    return false;
  }
};

/**
 * Returns bytes whose SHA-256 digest is the pinned one.
 * @param {Buffer} bytes - The bytes.
 * @param {string} expected - The pinned digest.
 * @param {string} what - What the bytes are, for the message.
 * @returns {Buffer} The bytes.
 * @throws {Error} When the digest differs.
 */
const verified = (bytes, expected, what) => {
  const digest = sha256(bytes);
  if (digest !== expected) {
    throw new Error(`install-z3: ${what} sha256 mismatch: expected ${expected}, got ${digest}`);
  }
  return bytes;
};

/**
 * Downloads the pinned wheel and returns the verified z3 binary in it.
 * @returns {Promise<Buffer>} The binary.
 * @throws {Error} When the download fails or a digest does not match.
 */
const downloadBinary = async () => {
  const response = await fetch(WHEEL_URL);
  if (!response.ok) {
    throw new Error(`install-z3: download failed with HTTP ${response.status}`);
  }
  const wheel = verified(Buffer.from(await response.arrayBuffer()), WHEEL_SHA256, "wheel");
  return verified(await extractMember(wheel, MEMBER), BINARY_SHA256, "binary");
};

/**
 * Installs the pinned z3 binary unless it is installed already.
 * @returns {Promise<string>} The path of the binary.
 * @throws {Error} On a platform other than linux-x64, or when the download fails or does not verify.
 */
const installZ3 = async () => {
  if (await isInstalled()) {
    return Z3_PATH;
  }
  if (process.platform !== "linux" || process.arch !== "x64") {
    throw new Error(`install-z3: only linux-x64 is pinned (got ${process.platform}-${process.arch})`);
  }
  await mkdir(path.dirname(Z3_PATH), { recursive: true });
  await writeFile(Z3_PATH, await downloadBinary());
  await chmod(Z3_PATH, EXECUTABLE_MODE);
  return Z3_PATH;
};

const [, script] = process.argv;
if (script === import.meta.filename) {
  const installed = await installZ3();
  console.log(`z3 ${Z3_VERSION} installed and verified at ${installed}`);
}

export { Z3_PATH, Z3_VERSION, installZ3 };
