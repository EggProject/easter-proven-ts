// Tests of what prepares a checkout: scripts/setup.sh, scripts/container-entrypoint.sh and scripts/install-golangci-lint.mjs. Each runs as a copy in a directory of its own, with the fakes of tests/setup-fakes.mjs, on every system and without the network.
import {
  COMMAND_FAILED,
  GOLANGCI_LINT_PATH,
  GOLANGCI_LINT_VERSION,
  NODE_DIRECTORY,
  NODE_VERSION,
  REPOSITORY_ROOT,
  SCRIPTS_PATH,
  SUCCESS,
} from "#scripts/settings.mjs";
import {
  access,
  constants,
  copyFile,
  mkdir,
  readFile,
  readdir,
  symlink,
  writeFile,
} from "node:fs/promises";
import {
  packProgram,
  pathWith,
  setupCheckout,
  takeCalls,
  withDirectory,
  writeExecutable,
} from "./setup-fakes.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

// The directory of the installed programs, and the name Node.js has in it.
const { base: NODE_NAME, dir: TOOLS } = path.parse(NODE_DIRECTORY);
const INTERRUPTED = 1;
const GIT_FAILED = 128;
const INSTALL_PACKAGES = "npm ci --no-audit --no-fund";
const BUILD_TOOLS = ["npm run --silent solvers:build", "npm run --silent golangci-lint:install"];

await test("setup.sh installs the Node.js of the processor, the packages and the tools", async (context) => {
  const platforms = { aarch64: "linux-arm64", x86_64: "linux-x64" };
  await Promise.all(
    Object.entries(platforms).map(async ([machine, platform]) => {
      await context.test(machine, async () => {
        await withDirectory(async (directory) => {
          const { checkout, setup } = await setupCheckout(directory, { isPinned: true });
          const { calls, output, status, temporary } = await setup({ machine });
          assert.equal(status, SUCCESS, output);
          assert.deepEqual(calls, [
            `curl https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-${platform}.tar.gz`,
            INSTALL_PACKAGES,
            ...BUILD_TOOLS,
          ]);
          assert.deepEqual(await readdir(path.join(checkout, TOOLS)), [NODE_NAME]);
          assert.deepEqual(temporary, []);
        });
      });
    }),
  );
});

await test("setup.sh installs the packages again only after a change of their files", async (context) => {
  await Promise.all(
    ["package.json", "package-lock.json", "packages/plugin/package.json"].map(async (file) => {
      await context.test(file, async () => {
        await withDirectory(async (directory) => {
          const { checkout, setup } = await setupCheckout(directory, { isPinned: true });
          await setup({});
          const unchanged = await setup({});
          assert.equal(unchanged.status, SUCCESS, unchanged.output);
          assert.deepEqual(unchanged.calls, BUILD_TOOLS);
          await writeFile(path.join(checkout, file), '{ "changed": true }\n');
          const changed = await setup({});
          assert.deepEqual(changed.calls, [INSTALL_PACKAGES, ...BUILD_TOOLS]);
        });
      });
    }),
  );
});

await test("setup.sh replaces an older Node.js and an unfinished one", async () => {
  await withDirectory(async (directory) => {
    const { checkout, setup } = await setupCheckout(directory, { isPinned: true });
    const node = path.join(checkout, NODE_DIRECTORY, "bin", "node");
    await writeExecutable(node, "#!/bin/sh\necho v1.0.0\n");
    await writeExecutable(path.join(checkout, `${NODE_DIRECTORY}.partial`, "unfinished"), "");
    const { output, status } = await setup({});
    assert.equal(status, SUCCESS, output);
    const found = new Set(await readdir(path.join(checkout, TOOLS), { recursive: true }));
    assert.deepEqual(found, new Set([NODE_NAME, `${NODE_NAME}/bin`, `${NODE_NAME}/bin/node`]));
    assert.equal(await readFile(node, "utf8"), `#!/bin/sh\necho v${NODE_VERSION}\n`);
  });
});

await test("setup.sh installs nothing from a download with another digest", async () => {
  await withDirectory(async (directory) => {
    const { checkout, setup } = await setupCheckout(directory, { isPinned: false });
    const { calls, status, temporary } = await setup({});
    assert.notEqual(status, SUCCESS);
    assert.ok(
      calls.every((call) => !call.startsWith("npm")),
      calls.join("\n"),
    );
    await assert.rejects(access(path.join(checkout, TOOLS)), { code: "ENOENT" });
    assert.deepEqual(temporary, []);
  });
});

await test("setup.sh leaves nothing behind after a failed or interrupted download", async () => {
  await withDirectory(async (directory) => {
    const { checkout, setup } = await setupCheckout(directory, { isPinned: true });
    const failed = await setup({ download: "failed" });
    assert.notEqual(failed.status, SUCCESS);
    assert.deepEqual(failed.temporary, []);
    const interrupted = await setup({ download: "interrupted" });
    // Without its trap for the signal the script would be killed: some shells then skip the clean-up.
    assert.equal(interrupted.status, INTERRUPTED, interrupted.output);
    assert.deepEqual(interrupted.temporary, []);
    await assert.rejects(access(path.join(checkout, TOOLS)), { code: "ENOENT" });
  });
});

await test("setup.sh stops when the settings have no line it can read", async () => {
  await withDirectory(async (directory) => {
    const { checkout, setup } = await setupCheckout(directory, { isPinned: true });
    await writeFile(path.join(checkout, "scripts", "settings.mjs"), "");
    const { calls, output, status } = await setup({});
    assert.notEqual(status, SUCCESS);
    assert.match(output, /has no line that sets PROJECT_NAME/u);
    assert.deepEqual(calls, []);
  });
});

await test("setup.sh stops on a system without a pinned Node.js", async () => {
  await withDirectory(async (directory) => {
    const { setup } = await setupCheckout(directory, { isPinned: true });
    const { calls, output, status } = await setup({ machine: "arm64", system: "Darwin" });
    assert.notEqual(status, SUCCESS);
    assert.match(output, /got Darwin-arm64\).*npm run container/u);
    assert.deepEqual(calls, []);
  });
});

/**
 * A program that logs its name and its arguments.
 * @param {string} name - The name.
 * @param {number} status - Its exit status.
 * @returns {string} The program.
 */
const logged = (name, status) => `#!/bin/sh\necho "${name} $*" >>"$FAKE_LOG"\nexit ${status}\n`;

// The locks that killed runs have left. The fake stops at each, as Git does at its own and ttsc at that of the build.
const LOCKS = [".cache/ttsc/plugins/key.lock.v3/owner", ".git/config.lock", ".git/index.lock"];
const FAKE_GIT = `#!/bin/sh
echo "git $*" >>"$FAKE_LOG"
for lock in ${LOCKS.join(" ")}; do if [ -e "$lock" ]; then exit ${GIT_FAILED}; fi; done
`;

/**
 * Writes a copy of scripts/container-entrypoint.sh in which /source and /workspace, which exist only in the container, stand in a directory, and the programs it calls.
 * @param {string} directory - An empty directory.
 * @returns {Promise<string>} The copy.
 */
const writeEntrypoint = async (directory) => {
  const text = await readFile(path.join(SCRIPTS_PATH, "container-entrypoint.sh"), "utf8");
  const copy = text.replaceAll(/\/(?:source|workspace)(?=\/)/gu, (name) => `${directory}${name}`);
  assert.ok(copy.includes(`${directory}/source/`), "/source is replaced");
  assert.ok(copy.includes(`${directory}/workspace/`), "/workspace is replaced");
  const programs = {
    "container-entrypoint.sh": copy,
    "fakes/git": FAKE_GIT,
    "fakes/rsync": logged("rsync", SUCCESS),
    ...Object.fromEntries(LOCKS.map((lock) => [`workspace/${lock}`, ""])),
    // The given command stands where setup.sh installs Node.js.
    [`workspace/${NODE_DIRECTORY}/bin/given-command`]: logged("given-command", COMMAND_FAILED),
    "workspace/scripts/setup.sh": logged("setup.sh", SUCCESS),
  };
  await Promise.all(
    Object.entries(programs).map(async ([file, program]) => {
      await writeExecutable(path.join(directory, file), program);
    }),
  );
  return path.join(directory, "container-entrypoint.sh");
};

await test("container-entrypoint.sh copies the checkout, prepares it and runs the command", async () => {
  await withDirectory(async (directory) => {
    const entrypoint = await writeEntrypoint(directory);
    const log = path.join(directory, "log");
    const variables = { FAKE_LOG: log, TTSC_CACHE_DIR: ".cache/ttsc" };
    const { output, status } = await runCaptured(entrypoint, ["given-command", "an argument"], {
      directory: path.join(directory, "workspace"),
      environment: { ...variables, PATH: pathWith(path.join(directory, "fakes")) },
    });
    assert.equal(status, COMMAND_FAILED, output);
    assert.deepEqual(await takeCalls(log), [
      `rsync --archive --no-owner --no-group --delete --filter=:- .gitignore --exclude=/.git ${directory}/source/ ${directory}/workspace/`,
      "git init --quiet",
      "git add --all",
      "setup.sh ",
      "given-command an argument",
    ]);
  });
});

const LINTER_MEMBER = `golangci-lint-${GOLANGCI_LINT_VERSION}-linux-amd64/golangci-lint`;
const LINTER = path.relative(REPOSITORY_ROOT, GOLANGCI_LINT_PATH);

// Makes Node.js report Linux on x64 and answers a download with FAKE_ARCHIVE, or with the status 404 when none is set.
const FAKE_RELEASE = `import { readFile } from "node:fs/promises";
Object.defineProperty(process, "platform", { value: "linux" });
Object.defineProperty(process, "arch", { value: "x64" });
const archive = process.env.FAKE_ARCHIVE;
globalThis.fetch = async () => archive ? new Response(await readFile(archive)) : new Response("", { status: 404 });
`;

/**
 * Writes a copy of scripts/install-golangci-lint.mjs whose settings pin a digest.
 * @param {string} directory - The directory that gets the copy.
 * @param {string} digest - The digest.
 * @returns {Promise<string>} The copy.
 */
const writeLinterInstaller = async (directory, digest) => {
  const settings = await readFile(path.join(SCRIPTS_PATH, "settings.mjs"), "utf8");
  const scripts = path.join(directory, "scripts");
  const script = path.join(scripts, "install-golangci-lint.mjs");
  await mkdir(scripts, { recursive: true });
  await copyFile(path.join(SCRIPTS_PATH, "install-golangci-lint.mjs"), script);
  await writeFile(
    path.join(scripts, "settings.mjs"),
    settings.replaceAll(/(?<=sha256: ")[0-9a-f]+(?=")/gu, () => digest),
  );
  return script;
};

/**
 * Runs a copy of scripts/install-golangci-lint.mjs whose settings pin a digest.
 * @param {string} directory - The directory that gets the copy and the installed program.
 * @param {string} digest - The digest.
 * @param {string} archive - The archive a download gives, or an empty text when the download fails.
 * @returns {Promise<{ readonly output: string, readonly status: number, readonly text: string }>} The output, the exit status and the text of the installed program, which can be run.
 */
const installLinter = async (directory, digest, archive) => {
  const script = await writeLinterInstaller(directory, digest);
  const preload = path.join(directory, "release.mjs");
  await writeFile(preload, FAKE_RELEASE);
  const { output, status } = await runCaptured(
    process.execPath,
    ["--import", pathToFileURL(preload).href, script],
    { environment: { ...process.env, FAKE_ARCHIVE: archive } },
  );
  const program = path.join(directory, LINTER);
  await access(program, constants.X_OK);
  return { output, status, text: await readFile(program, "utf8") };
};

await test("install-golangci-lint.mjs keeps the pinned release and replaces another one", async () => {
  await withDirectory(async (directory) => {
    const old = await packProgram(directory, LINTER_MEMBER, "old release");
    const current = await packProgram(directory, LINTER_MEMBER, "current release");
    const installed = await installLinter(directory, old.digest, old.archive);
    const kept = await installLinter(directory, old.digest, "");
    const replaced = await installLinter(directory, current.digest, current.archive);
    for (const { output, status } of [installed, kept, replaced]) {
      assert.equal(status, SUCCESS, output);
    }
    assert.deepEqual(
      [installed.text, kept.text, replaced.text],
      ["old release", "old release", "current release"],
    );
  });
});

await test("install-golangci-lint.mjs runs when its path contains a link", async () => {
  await withDirectory(async (directory) => {
    const link = path.join(directory, "link");
    await symlink(directory, link);
    const { archive, digest } = await packProgram(directory, LINTER_MEMBER, "pinned release");
    const { output, text } = await installLinter(link, digest, archive);
    assert.equal(text, "pinned release", output);
  });
});

await test("install-golangci-lint.mjs replaces a changed program and refuses another archive", async () => {
  await withDirectory(async (directory) => {
    const pinned = await packProgram(directory, LINTER_MEMBER, "pinned release");
    const another = await packProgram(directory, LINTER_MEMBER, "another release");
    await installLinter(directory, pinned.digest, pinned.archive);
    await writeFile(path.join(directory, LINTER), "changed");
    const refused = await installLinter(directory, pinned.digest, another.archive);
    assert.match(refused.output, /archive sha256 mismatch/u);
    assert.equal(refused.text, "changed");
    const repaired = await installLinter(directory, pinned.digest, pinned.archive);
    assert.equal(repaired.text, "pinned release", repaired.output);
  });
});
