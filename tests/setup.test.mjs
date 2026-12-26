// Tests of what prepares a checkout: scripts/setup.sh and scripts/container-entrypoint.sh. Each runs as a copy in a directory of its own, with the fakes of tests/setup-fakes.mjs, on every system and without the network.
import {
  COMMAND_FAILED,
  MISE_RELEASES_ADDRESS,
  MISE_VERSION,
  SCRIPTS_PATH,
  SUCCESS,
  TOOLS_DIRECTORY,
} from "#scripts/settings.mjs";
import { access, readFile, readdir, realpath, writeFile } from "node:fs/promises";
import {
  pathWith,
  setupCheckout,
  takeCalls,
  withDirectory,
  writeExecutable,
} from "./setup-fakes.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

const INTERRUPTED = 1;
const GIT_FAILED = 128;
const INSTALL_PACKAGES = "npm ci --no-audit --no-fund";
const BUILD_SOLVER = "npm run --silent solvers:build -- current";
const INSTALL_TOOLS = ["mise install --locked", "mise where node", "mise which golangci-lint"];
const LINKS = ["golangci-lint", "node", "npm", "npx"];

await test("setup.sh installs the mise of the processor, the tools and the packages", async (context) => {
  const platforms = { aarch64: "linux-arm64", x86_64: "linux-x64" };
  await Promise.all(
    Object.entries(platforms).map(async ([machine, platform]) => {
      await context.test(machine, async () => {
        await withDirectory(async (directory) => {
          const { checkout, setup } = await setupCheckout(directory, { isPinned: true });
          const { calls, output, status, temporary } = await setup({ machine });
          assert.equal(status, SUCCESS, output);
          assert.deepEqual(calls, [
            `curl ${MISE_RELEASES_ADDRESS}/v${MISE_VERSION}/mise-v${MISE_VERSION}-${platform}`,
            ...INSTALL_TOOLS,
            INSTALL_PACKAGES,
            BUILD_SOLVER,
          ]);
          const programs = path.join(checkout, TOOLS_DIRECTORY, "bin");
          assert.deepEqual(new Set(await readdir(programs)), new Set([...LINKS, "mise"]));
          // Everything that mise installs stays in the checkout.
          const inside = await realpath(path.join(checkout, TOOLS_DIRECTORY));
          const targets = await Promise.all(
            LINKS.map(async (name) => realpath(path.join(programs, name))),
          );
          assert.ok(targets.every((target) => target.startsWith(`${inside}/mise/`)));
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
          assert.deepEqual(unchanged.calls, [...INSTALL_TOOLS, BUILD_SOLVER]);
          await writeFile(path.join(checkout, file), '{ "changed": true }\n');
          const changed = await setup({});
          assert.deepEqual(changed.calls, [...INSTALL_TOOLS, INSTALL_PACKAGES, BUILD_SOLVER]);
        });
      });
    }),
  );
});

await test("setup.sh leaves z3 to the tasks of Turborepo in a run on GitHub", async () => {
  await withDirectory(async (directory) => {
    const { setup } = await setupCheckout(directory, { isPinned: true });
    const { calls, output, status } = await setup({ isRemote: true });
    assert.equal(status, SUCCESS, output);
    assert.ok(calls.includes(INSTALL_PACKAGES));
    assert.ok(!calls.includes(BUILD_SOLVER));
  });
});

await test("setup.sh stops when mise does not say where a program is", async () => {
  await withDirectory(async (directory) => {
    const { checkout, setup } = await setupCheckout(directory, { isPinned: true });
    for (const failure of ["where", "which"]) {
      // oxlint-disable-next-line eslint/no-await-in-loop -- both runs work on one checkout
      const { status } = await setup({ failure });
      assert.notEqual(status, SUCCESS, failure);
    }
    assert.deepEqual(await readdir(path.join(checkout, TOOLS_DIRECTORY, "bin")), ["mise"]);
  });
});

await test("setup.sh replaces another mise", async () => {
  await withDirectory(async (directory) => {
    const { checkout, setup } = await setupCheckout(directory, { isPinned: true });
    const mise = path.join(checkout, TOOLS_DIRECTORY, "bin", "mise");
    await writeExecutable(mise, "#!/bin/sh\necho an older one\n");
    const { calls, output, status } = await setup({});
    assert.equal(status, SUCCESS, output);
    const [download] = calls;
    assert.ok(download.startsWith("curl "));
    assert.match(await readFile(mise, "utf8"), /mise \$\*/u);
  });
});

await test("setup.sh installs nothing from a download with another digest", async () => {
  await withDirectory(async (directory) => {
    const { checkout, setup } = await setupCheckout(directory, { isPinned: false });
    const { calls, status, temporary } = await setup({});
    assert.notEqual(status, SUCCESS);
    assert.ok(
      calls.every((call) => call.startsWith("curl ")),
      calls.join("\n"),
    );
    await assert.rejects(access(path.join(checkout, TOOLS_DIRECTORY)), { code: "ENOENT" });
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
    await assert.rejects(access(path.join(checkout, TOOLS_DIRECTORY)), { code: "ENOENT" });
  });
});

await test("setup.sh stops when the settings have no line it can read", async () => {
  await withDirectory(async (directory) => {
    const { checkout, setup } = await setupCheckout(directory, { isPinned: true });
    // An expression is no value that a shell can read.
    const line = "const PROJECT_NAME = NAME;\n";
    await writeFile(path.join(checkout, "scripts", "settings.mjs"), line);
    const { calls, output, status } = await setup({});
    assert.notEqual(status, SUCCESS);
    assert.match(output, /has no line that sets PROJECT_NAME/u);
    assert.deepEqual(calls, []);
  });
});

await test("setup.sh stops on a system without a pinned mise", async () => {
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
const LOCKS = [
  "node_modules/.cache/ttsc/plugins/key.lock.v3/owner",
  ".git/config.lock",
  ".git/index.lock",
];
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
    // The given command stands where setup.sh links the programs.
    [`workspace/${TOOLS_DIRECTORY}/bin/given-command`]: logged("given-command", COMMAND_FAILED),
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
    const { output, status } = await runCaptured(entrypoint, ["given-command", "an argument"], {
      directory: path.join(directory, "workspace"),
      environment: { FAKE_LOG: log, PATH: pathWith(path.join(directory, "fakes")) },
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
