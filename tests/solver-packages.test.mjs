// Tests of the solver platform packages: they agree with the pins the plugin compiles in (packages/plugin/go/solvers/binaries.json) and with the optional dependencies, and every built file is a program for its platform with its pinned SHA-256. None of them is run here, because most are for another platform than the computer of the test: they are checked by digest and by the header of each file.
import {
  BINARIES_PATH,
  NO_NETWORK,
  PACKAGES_PATH,
  PROJECT_NAME,
  REPOSITORY_ROOT,
  SCRIPTS_PATH,
} from "#scripts/settings.mjs";
import {
  buildSolverPackages,
  packageDirectory,
  pinnedSolvers,
} from "#scripts/build-solver-packages.mjs";
import { cp, mkdtemp, readFile, readdir, rm } from "node:fs/promises";
import assert from "node:assert/strict";
import { buffer } from "node:stream/consumers";
import { createReadStream } from "node:fs";
import os from "node:os";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

const PLATFORM_PACKAGE_PREFIX = "z3-";
const PLATFORM_PARTS = 2;

/**
 * The fields of a package.json the tests read.
 * @typedef {{ readonly name?: string, readonly version?: string, readonly os?: readonly string[], readonly cpu?: readonly string[], readonly files?: readonly string[], readonly optionalDependencies?: Readonly<Record<string, string>> }} PackageManifest
 */

/**
 * Reads a package.json.
 * @param {string} directory - The package directory.
 * @returns {Promise<PackageManifest>} Its fields.
 */
const manifest = async (directory) => {
  const parsed = /** @type {PackageManifest} */ (
    JSON.parse(await readFile(path.join(directory, "package.json"), "utf8"))
  );
  return parsed;
};

// The header of an executable file: ELF (the System V ABI, e_ident and e_machine), Mach-O (mach-o/loader.h, magic and cputype) and PE (the Microsoft PE format, the MS-DOS stub, the signature and Machine).
const HEADER_SIZE = 1024;
const ELF_MAGIC = "7f454c46";
const ELF_CLASS_OFFSET = 4;
const ELF_64_BIT = 2;
const ELF_MACHINE_OFFSET = 18;
const ELF_X86_64 = 0x3e;
const ELF_AARCH64 = 0xb7;
const MACH_O_64_MAGIC = 0xfe_ed_fa_cf;
const MACH_O_CPU_TYPE_OFFSET = 4;
const MACH_O_X86_64 = 0x01_00_00_07;
const MACH_O_ARM64 = 0x01_00_00_0c;
const PE_STUB = "MZ";
const PE_HEADER_POINTER = 0x3c;
const PE_SIGNATURE = "50450000";
const PE_SIGNATURE_SIZE = 4;
const PE_AMD64 = 0x86_64;
const MAGIC_START = 0;
const MAGIC_SIZE = 4;
const STUB_SIZE = 2;
const SINGLE_BYTE = 1;

/**
 * The machine of a 64-bit ELF file.
 * @param {Buffer} header - The first bytes of the file.
 * @returns {string} For example elf-x86-64, or unknown.
 */
const elfKind = (header) => {
  const machines = new Map([
    [ELF_X86_64, "elf-x86-64"],
    [ELF_AARCH64, "elf-aarch64"],
  ]);
  return header[ELF_CLASS_OFFSET] === ELF_64_BIT
    ? (machines.get(header.readUInt16LE(ELF_MACHINE_OFFSET)) ?? "unknown")
    : "unknown";
};

/**
 * The machine of a 64-bit Mach-O file.
 * @param {Buffer} header - The first bytes of the file.
 * @returns {string} For example mach-o-arm64, or unknown.
 */
const machOKind = (header) => {
  const machines = new Map([
    [MACH_O_X86_64, "mach-o-x86-64"],
    [MACH_O_ARM64, "mach-o-arm64"],
  ]);
  return machines.get(header.readUInt32LE(MACH_O_CPU_TYPE_OFFSET)) ?? "unknown";
};

/**
 * The machine of a PE file: only x86-64 is known.
 * @param {Buffer} header - The first bytes of the file.
 * @returns {string} pe-x86-64, or unknown.
 */
const portableExecutableKind = (header) => {
  const signature = header.readUInt32LE(PE_HEADER_POINTER);
  const isPortableExecutable =
    header.toString("hex", signature, signature + PE_SIGNATURE_SIZE) === PE_SIGNATURE;
  return isPortableExecutable && header.readUInt16LE(signature + PE_SIGNATURE_SIZE) === PE_AMD64
    ? "pe-x86-64"
    : "unknown";
};

/**
 * The executable format and the machine of a file, read from its header.
 * @param {Buffer} header - The first bytes of the file.
 * @returns {string} For example elf-x86-64, or unknown.
 */
const executableKind = (header) => {
  if (header.toString("hex", MAGIC_START, MAGIC_SIZE) === ELF_MAGIC) {
    return elfKind(header);
  }
  if (header.readUInt32LE(MAGIC_START) === MACH_O_64_MAGIC) {
    return machOKind(header);
  }
  return header.toString("latin1", MAGIC_START, STUB_SIZE) === PE_STUB
    ? portableExecutableKind(header)
    : "unknown";
};

/**
 * Reads the first bytes of a file.
 * @param {string} location - The file.
 * @returns {Promise<Buffer>} Its header.
 */
const headerOf = async (location) => {
  const header = await buffer(
    createReadStream(location, { end: HEADER_SIZE - SINGLE_BYTE, start: MAGIC_START }),
  );
  return header;
};

/**
 * Orders text by UTF-16 code units, like the default sort of an array.
 * @param {string} first - A text.
 * @param {string} second - Another text.
 * @returns {number} Negative, zero or positive.
 */
const compareText = (first, second) => Number(first > second) - Number(first < second);

// The executable format each npm platform runs.
const platformKinds = new Map([
  ["linux-x64", "elf-x86-64"],
  ["linux-arm64", "elf-aarch64"],
  ["darwin-x64", "mach-o-x86-64"],
  ["darwin-arm64", "mach-o-arm64"],
  ["win32-x64", "pe-x86-64"],
]);

/**
 * A rule as `oxlint --rules --format=json` lists it.
 * @typedef {{ readonly scope: string, readonly value: string }} OxlintRule
 */

/**
 * Each pinned platform package: its solver and its platform.
 * @returns {Promise<{ solver: string, platform: string }[]>} The packages.
 */
const pinnedPackages = async () => {
  const pinned = await pinnedSolvers();
  return Object.entries(pinned).flatMap(([solver, { platforms }]) =>
    Object.keys(platforms).map((platform) => ({ platform, solver })),
  );
};

/**
 * Checks the package.json and the licence of a platform package.
 * @param {string} solver - The solver.
 * @param {string} platform - The npm name of the platform.
 * @param {string | undefined} version - The version of the plugin.
 * @returns {Promise<void>} When it is checked.
 */
const checkPlatformPackage = async (solver, platform, version) => {
  const directory = packageDirectory(solver, platform);
  const platformManifest = await manifest(directory);
  const [operatingSystem, architecture] = platform.split("-", PLATFORM_PARTS);
  assert.deepEqual(
    {
      cpu: platformManifest.cpu,
      files: platformManifest.files,
      name: platformManifest.name,
      os: platformManifest.os,
      version: platformManifest.version,
    },
    {
      cpu: [architecture],
      files: ["bin", "LICENSE.txt"],
      name: `@easter-proven-ts/${solver}-${platform}`,
      os: [operatingSystem],
      version,
    },
  );
  assert.match(await readFile(path.join(directory, "LICENSE.txt"), "utf8"), /MIT License/u);
};

await test("the solver platform packages, the optional dependencies and binaries.json agree", async () => {
  const [plugin, project, expected, entries] = await Promise.all([
    manifest(path.join(PACKAGES_PATH, "plugin")),
    manifest(REPOSITORY_ROOT),
    pinnedPackages(),
    readdir(PACKAGES_PATH),
  ]);
  const names = expected.map(({ platform, solver }) => `${solver}-${platform}`);
  assert.deepEqual(
    entries.filter((name) => name.startsWith(PLATFORM_PACKAGE_PREFIX)).toSorted(compareText),
    names.toSorted(compareText),
  );
  assert.deepEqual(
    plugin.optionalDependencies,
    Object.fromEntries(names.map((name) => [`@easter-proven-ts/${name}`, plugin.version])),
  );
  assert.deepEqual(
    project.optionalDependencies,
    Object.fromEntries(names.map((name) => [`@easter-proven-ts/${name}`, `file:packages/${name}`])),
  );
  await Promise.all(
    expected.map(async ({ platform, solver }) =>
      checkPlatformPackage(solver, platform, plugin.version),
    ),
  );
});

await test("every built solver file is a program for its platform, with the pinned SHA-256", async () => {
  // Every platform package is built, or checked against its pinned digests when it is built already.
  await buildSolverPackages([]);
  const pinned = await pinnedSolvers();
  const files = Object.entries(pinned).flatMap(([solver, { platforms }]) => {
    return Object.entries(platforms).flatMap(([platform, { files: platformFiles }]) => {
      const locations = platformFiles.map((file) => {
        const location = path.join(packageDirectory(solver, platform), file.path);
        return { location, platform };
      });
      return locations;
    });
  });
  const kinds = await Promise.all(
    files.map(async ({ location }) => executableKind(await headerOf(location))),
  );
  assert.deepEqual(
    kinds,
    files.map(({ platform }) => platformKinds.get(platform)),
  );
});

/**
 * Copies the program that builds the packages, with the files that it reads.
 * @param {string} directory - The folder that takes the place of the repository.
 * @returns {Promise<void>} When they are copied.
 */
const copyBuild = async (directory) => {
  const scripts = ["build-solver-packages.mjs", "settings.mjs", "zip.mjs"];
  const files = [...scripts.map((file) => path.join(SCRIPTS_PATH, file)), BINARIES_PATH];
  await Promise.all(
    files.map(async (file) => {
      await cp(file, path.join(directory, path.relative(REPOSITORY_ROOT, file)));
    }),
  );
};

/**
 * Builds a package in a folder of its own, with an answer of the test in place of the download.
 * @param {string} directory - The folder.
 * @param {string} answer - What fetch does, as the body of an arrow function.
 * @returns {Promise<import("#scripts/child-process.mjs").CapturedRun>} The exit status and the output.
 */
const buildWith = async (directory, answer) => {
  const code = `globalThis.fetch = async () => ${answer}`;
  const program = path.join(directory, "scripts", "build-solver-packages.mjs");
  const replaced = `data:text/javascript,${encodeURIComponent(code)}`;
  return runCaptured(process.execPath, ["--import", replaced, program, "linux-x64"], { directory });
};

await test("a build without a network ends with a status of its own, and one with a wrong file does not", async () => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-`));
  try {
    await copyBuild(directory);
    const offline = await buildWith(directory, '{ throw new TypeError("fetch failed"); }');
    assert.equal(offline.status, NO_NETWORK, offline.output);
    const wrong = await buildWith(directory, 'new Response("other")');
    assert.match(wrong.output, /sha256 mismatch/u);
    assert.notEqual(wrong.status, NO_NETWORK);
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
});
