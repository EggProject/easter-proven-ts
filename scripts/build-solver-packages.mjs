// Builds the platform packages of the solvers the plugin ships (packages/<solver>-<platform>, for example packages/z3-linux-x64). For each platform it downloads the pinned wheel from PyPI, checks the wheel's SHA-256, extracts the pinned files and checks each file's SHA-256. The pins are packages/plugin/go/solvers/binaries.json, the same digests the plugin checks at every run. A package whose files already match is left as it is, and the wheels are handled one after the other, so only one is in memory at a time. Arguments: the platforms to build (linux-x64, darwin-arm64, ..., or current for the one of this computer); without arguments every platform is built. See docs/wiki/Inside-the-Solver.md for why z3 is a pinned binary over stdin.
import {
  ARGUMENTS_START,
  BINARIES_PATH,
  EMPTY_LENGTH,
  EXECUTABLE_MODE,
  FILE_MODE,
  NO_NETWORK,
  PACKAGES_PATH,
} from "./settings.mjs";
import { chmod, mkdir, readFile, writeFile } from "node:fs/promises";
import { constants } from "node:http2";
import { createHash } from "node:crypto";
import { extractMember } from "./zip.mjs";
import path from "node:path";

/**
 * A file of a platform package: its name in the wheel, its path in the package and its SHA-256 digest.
 * @typedef {{ readonly member: string, readonly path: string, readonly sha256: string }} PinnedFile
 */

/**
 * The platform package of a solver for one platform: the wheel it is built from and its files.
 * @typedef {{ readonly wheel: string, readonly wheelSha256: string, readonly executable: string, readonly files: readonly PinnedFile[] }} PinnedPlatform
 */

/**
 * A pinned solver release and its platform packages, keyed by the npm platform name.
 * @typedef {{ readonly version: string, readonly release: string, readonly platforms: Readonly<Record<string, PinnedPlatform>> }} PinnedSolver
 */

/**
 * The SHA-256 digest of bytes, in hexadecimal.
 * @param {Buffer} bytes - The bytes.
 * @returns {string} The digest.
 */
const sha256 = (bytes) => createHash("sha256").update(bytes).digest("hex");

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
    throw new Error(
      `build-solver-packages: ${what} sha256 mismatch: expected ${expected}, got ${digest}`,
    );
  }
  return bytes;
};

/**
 * The pinned solvers, keyed by name.
 * @returns {Promise<Readonly<Record<string, PinnedSolver>>>} The solvers of packages/plugin/go/solvers/binaries.json.
 */
const pinnedSolvers = async () => {
  const parsed = /** @type {Readonly<Record<string, PinnedSolver>>} */ (
    JSON.parse(await readFile(BINARIES_PATH, "utf8"))
  );
  return parsed;
};

// The argument that stands for the platform of this computer.
const CURRENT = "current";

/**
 * The npm name of the platform this process runs on, for example linux-x64.
 * @returns {string} The name.
 */
const currentPlatform = () => `${process.platform}-${process.arch}`;

/**
 * The directory of the platform package of a solver in this repository.
 * @param {string} solver - The name of the solver, for example z3.
 * @param {string} platform - The npm name of the platform, for example linux-x64.
 * @returns {string} The directory.
 */
const packageDirectory = (solver, platform) => path.join(PACKAGES_PATH, `${solver}-${platform}`);

/**
 * Whether every file of a platform package is in place with its pinned digest.
 * @param {string} directory - The package directory.
 * @param {PinnedPlatform} platform - The pins of the package.
 * @returns {Promise<boolean>} True when every file matches.
 */
const isBuilt = async (directory, platform) => {
  try {
    const matches = await Promise.all(
      platform.files.map(
        async (file) => sha256(await readFile(path.join(directory, file.path))) === file.sha256,
      ),
    );
    return matches.every(Boolean);
  } catch {
    return false;
  }
};

/**
 * The failure of a download that got no answer. Everything else that fails is a defect.
 */
class NetworkError extends Error {
  name = "NetworkError";
}

/**
 * Asks for a file.
 * @param {string} address - Its address.
 * @returns {Promise<{ readonly bytes: Buffer, readonly status: number }>} The answer.
 * @throws {NetworkError} When there is none.
 */
const download = async (address) => {
  // A wrong address is a defect, so it is read outside of the try.
  const place = new URL(address);
  try {
    const response = await fetch(place);
    return { bytes: Buffer.from(await response.arrayBuffer()), status: response.status };
  } catch (error) {
    throw new NetworkError(`build-solver-packages: no answer from ${address}`, { cause: error });
  }
};

/**
 * Downloads a pinned wheel and returns it after its digest is checked.
 * @param {PinnedPlatform} platform - The pins of the package.
 * @returns {Promise<Buffer>} The wheel.
 * @throws {Error} When the download fails or the digest differs.
 */
const downloadWheel = async (platform) => {
  const { bytes, status } = await download(platform.wheel);
  if (status !== constants.HTTP_STATUS_OK) {
    throw new Error(
      `build-solver-packages: download of ${platform.wheel} failed with HTTP ${status}`,
    );
  }
  return verified(bytes, platform.wheelSha256, platform.wheel);
};

/**
 * A downloaded wheel and the package directory its files go to.
 * @typedef {{ readonly wheel: Buffer, readonly directory: string, readonly platform: PinnedPlatform }} Extraction
 */

/**
 * Writes the pinned files of a wheel into a package directory, one after the other, each after its digest is checked.
 * @param {Extraction} extraction - The wheel, the package directory and the pins of the package.
 * @param {readonly PinnedFile[]} remaining - The files still to write.
 * @returns {Promise<void>} When every file is written.
 * @throws {Error} When a member is missing or its digest differs.
 */
const writeFiles = async (extraction, remaining) => {
  if (remaining.length === EMPTY_LENGTH) {
    return;
  }
  const { wheel, directory, platform } = extraction;
  const [file, ...rest] = remaining;
  const bytes = verified(
    await extractMember(wheel, file.member),
    file.sha256,
    `${file.member} of ${platform.wheel}`,
  );
  const target = path.join(directory, file.path);
  await mkdir(path.dirname(target), { recursive: true });
  await writeFile(target, bytes);
  await chmod(target, file.path === platform.executable ? EXECUTABLE_MODE : FILE_MODE);
  await writeFiles(extraction, rest);
};

/**
 * One platform package to build.
 * @typedef {{ readonly solver: string, readonly platformName: string, readonly platform: PinnedPlatform }} PlannedBuild
 */

/**
 * Builds platform packages one after the other, so that only one wheel is in memory at a time, and skips a package whose files are in place already.
 * @param {readonly PlannedBuild[]} remaining - The packages still to build.
 * @returns {Promise<string[]>} The directories of the packages.
 * @throws {Error} When a download fails or a digest differs.
 */
const buildInOrder = async (remaining) => {
  if (remaining.length === EMPTY_LENGTH) {
    return [];
  }
  const [{ solver, platformName, platform }, ...rest] = remaining;
  const directory = packageDirectory(solver, platformName);
  if (!(await isBuilt(directory, platform))) {
    await writeFiles({ directory, platform, wheel: await downloadWheel(platform) }, platform.files);
  }
  return [directory, ...(await buildInOrder(rest))];
};

/**
 * The packages to build for the selected platforms of every pinned solver.
 * @param {Readonly<Record<string, PinnedSolver>>} pinned - The pinned solvers.
 * @param {readonly string[]} platforms - The npm names of the platforms; empty selects every platform.
 * @returns {PlannedBuild[]} The packages.
 * @throws {Error} When a platform is not pinned.
 */
const plannedBuilds = (pinned, platforms) => {
  return Object.entries(pinned).flatMap(([solver, { platforms: pinnedPlatforms }]) => {
    const selected = platforms.length === EMPTY_LENGTH ? Object.keys(pinnedPlatforms) : platforms;
    return selected.map((platformName) => {
      if (!Object.hasOwn(pinnedPlatforms, platformName)) {
        throw new Error(
          `build-solver-packages: no ${solver} package is pinned for ${platformName}`,
        );
      }
      return { platform: pinnedPlatforms[platformName], platformName, solver };
    });
  });
};

/**
 * Builds the platform packages of every pinned solver.
 * @param {readonly string[]} platforms - The npm names of the platforms to build; empty builds every platform.
 * @returns {Promise<string[]>} The directories of the built packages.
 * @throws {Error} When a platform is not pinned, a download fails or a digest differs.
 */
const buildSolverPackages = async (platforms) =>
  buildInOrder(plannedBuilds(await pinnedSolvers(), platforms));

/**
 * Builds what the arguments name, and says what it built.
 * @returns {Promise<void>} When it is built.
 */
const build = async () => {
  const platforms = process.argv.slice(ARGUMENTS_START);
  const built = await buildSolverPackages(
    platforms.map((platform) => (platform === CURRENT ? currentPlatform() : platform)),
  );
  for (const directory of built) {
    console.log(`built and verified ${directory}`);
  }
};

/**
 * Gives a missing network a status of its own.
 * @param {unknown} error - Why the build failed.
 * @returns {void}
 * @throws {unknown} The error, when it is another one.
 */
const report = (error) => {
  if (!(error instanceof NetworkError)) {
    throw error;
  }
  console.error(error);
  process.exitCode = NO_NETWORK;
};

if (import.meta.main) {
  try {
    await build();
  } catch (error) {
    report(error);
  }
}

export { buildSolverPackages, currentPlatform, packageDirectory, pinnedSolvers };
