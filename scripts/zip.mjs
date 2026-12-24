// Reads one member of a ZIP archive, such as a Python wheel, without a dependency: the end of central directory record, the central directory entries and the stored or deflated data of a member (APPNOTE.TXT, the ZIP file format specification).
import { NOT_FOUND } from "./settings.mjs";
import { inflateRaw } from "node:zlib";
import { promisify } from "node:util";

// The layout of a ZIP archive (APPNOTE.TXT): the end of central directory record and the central directory entries.
const END_OF_CENTRAL_DIRECTORY_SIGNATURE = Uint8Array.fromHex("504b0506");
const END_OF_CENTRAL_DIRECTORY_SIZE = 22;
const ENTRY_COUNT_OFFSET = 10;
const DIRECTORY_START_OFFSET = 16;
const CENTRAL_ENTRY_SIGNATURE = 0x02_01_4b_50;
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
const NO_ENTRY = 0;
const ONE_ENTRY = 1;
const inflate = promisify(inflateRaw);

/**
 * Finds the end of central directory record of a ZIP archive.
 * @param {Buffer} zip - The archive.
 * @returns {number} Its offset.
 * @throws {Error} When the archive has no such record.
 */
const endOfCentralDirectory = (zip) => {
  const found = zip.lastIndexOf(
    END_OF_CENTRAL_DIRECTORY_SIGNATURE,
    zip.length - END_OF_CENTRAL_DIRECTORY_SIZE,
  );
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

export { extractMember };
