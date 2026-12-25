// Tests of the program scripts/audit.mjs as the workflow audit runs it: its exit status and what it asks npm to do. Fakes stand in for npm and for the registry. tests/audit.test.mjs holds what npm answers.
import {
  OLDEST_NPM,
  REGISTRY_TIMEOUT,
  REPOSITORY_ROOT,
  SUCCESS,
  WORKFLOWS_PATH,
} from "#scripts/settings.mjs";
import { mkdir, readFile, readdir, writeFile } from "node:fs/promises";
import { withDirectory, writeExecutable } from "./setup-fakes.mjs";
import assert from "node:assert/strict";
import { parse } from "yaml";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

// The workflow and the skill pull-requests tell the results apart by these numbers.
const NOT_CHECKED = 1;
const FOUND = 3;
const ONE_LOCK_FILE = 1;
const UNCHANGED = "module.exports = (value) => value;";

// Keeps its arguments, one per line, and says where its files are.
const SILENT_NPM = `#!/bin/sh
printf '%s\\n' "$@" >"$(dirname "$0")/$$.arguments"
[ "$1" = root ] && echo "$(dirname "$0")/global" && exit
`;

// The files of the fake npm. It installs what the lock file states, and keeps the options that it gets.
const NPM_FILES = {
  "global/npm/node_modules/@npmcli/arborist/index.js": `
  const { readFileSync, writeFileSync } = require("node:fs");
  module.exports = class {
    constructor(options) {
      const programs = __dirname.replace(/global.npm.*$/u, "");
      writeFileSync(programs + crypto.randomUUID() + ".options", JSON.stringify(options));
      this.data = JSON.parse(readFileSync(options.path + "/package-lock.json", "utf8"));
    }
    async buildIdealTree() {
      return { inventory: new Map(), meta: { commit: () => {}, data: this.data }, package: {} };
    }
  };
  module.exports.Node = class {
    constructor({ name: folder, pkg: { entry, name } }) {
      this.entry = folder === name ? entry : { ...entry, name };
    }
  };
  module.exports.Shrinkwrap = { metaFromNode: ({ entry }) => entry };`,
  "global/npm/node_modules/npm-normalize-package-bin/index.js": UNCHANGED,
  "global/npm/node_modules/npm-package-arg/index.js": "",
  "global/npm/node_modules/npm-pick-manifest/index.js": "",
  "global/npm/package.json": JSON.stringify({ version: OLDEST_NPM }),
};

/**
 * A fake npm that reports two packages: the one that is asked about each time, found by its version, and another one, whose range shows the key of the first one in the lock file.
 * @param {object} fields - The fields of the other one that matter to the test.
 * @returns {string} The text of the program.
 */
const fakeNpm = (fields) => {
  const other = { fixAvailable: true, name: "other", nodes: ["other"], via: [] };
  const program = `
  const { packages } = JSON.parse(require("node:fs").readFileSync("package-lock.json", "utf8"));
  const control = Object.keys(packages).filter((key) => packages[key].version === "0.1.1");
  const other = { ...${JSON.stringify({ ...other, severity: "low", ...fields })}, range: control.join() };
  console.log(JSON.stringify({ vulnerabilities: { control: { nodes: control }, other } }));`;
  return `${SILENT_NPM}exec "${process.execPath}" --eval '${program}'\n`;
};

// A fake Git that names a lock file to each caller, and then fails for the program, which alone asks with -z.
const BROKEN_GIT = `#!/bin/sh
case "$*" in
  *-z*) printf '100644 package-lock.json\\0'; exit 1 ;;
  *) echo package-lock.json ;;
esac
`;

// Answers for the registry with the entries of the lock files of this repository.
const REGISTRY = `
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
const files = execFileSync("git", ["ls-files", "*package-lock.json"], { encoding: "utf8" }).trim();
const manifests = {};
for (const file of files.split("\\n")) {
  const { packages } = JSON.parse(readFileSync(file, "utf8"));
  for (const [location, { name = location.split("node_modules/").at(-1), ...entry }] of Object.entries(packages)) {
    const { integrity, resolved, version } = entry;
    const dist = { integrity, tarball: resolved };
    manifests[\`\${name} \${version}\`] = { dist, entry, name, version };
  }
}
globalThis.fetch = async (address, { signal }) => {
  // Without a time limit the check would wait until the job is stopped, and say nothing.
  signal.throwIfAborted();
  const [name, version] = address.replace("https://registry.npmjs.org/", "").split("/");
  return Response.json(manifests[\`\${decodeURIComponent(name)} \${version}\`]);
};
`;

/**
 * The arguments of each call of the fake npm.
 * @param {string} programs - The folder of the fake.
 * @returns {Promise<string[][]>} The arguments.
 */
const callsIn = async (programs) => {
  const files = await readdir(programs);
  const logs = files.filter((file) => file.endsWith(".arguments"));
  return Promise.all(
    logs.map(async (file) => {
      const text = await readFile(path.join(programs, file), "utf8");
      return text.trim().split("\n");
    }),
  );
};

/**
 * The options of each installation that the fake npm worked out.
 * @param {string} programs - The folder of the fake.
 * @returns {Promise<Readonly<Record<string, unknown>>[]>} The options.
 */
const optionsIn = async (programs) => {
  const files = await readdir(programs);
  const logs = files.filter((file) => file.endsWith(".options"));
  return Promise.all(
    logs.map(async (file) => {
      const text = await readFile(path.join(programs, file), "utf8");
      return /** @type {Readonly<Record<string, unknown>>} */ (JSON.parse(text));
    }),
  );
};

/**
 * Runs the program with fakes.
 * @param {Readonly<Record<string, string>>} fakes - The text of each fake, by the name of the program.
 * @returns {Promise<{ readonly calls: readonly (readonly string[])[], readonly left: readonly string[], readonly options: readonly Readonly<Record<string, unknown>>[], readonly output: string, readonly status: number }>} The exit status, the output, the arguments of each call of npm, the options of each installation that it works out, and what is left in the folder for temporary files.
 */
const runWith = async (fakes) => {
  const result = await withDirectory(async (directory) => {
    const programs = path.join(directory, "programs");
    const temporary = path.join(directory, "temporary");
    const preload = path.join(directory, "registry.mjs");
    await mkdir(temporary);
    await writeFile(preload, REGISTRY);
    await Promise.all(
      Object.entries({ ...NPM_FILES, ...fakes }).map(async ([name, text]) => {
        await writeExecutable(path.join(programs, name), text);
      }),
    );
    const { output, status } = await runCaptured(
      process.execPath,
      ["--import", pathToFileURL(preload).href, "scripts/audit.mjs"],
      {
        directory: REPOSITORY_ROOT,
        environment: {
          ...process.env,
          PATH: `${programs}${path.delimiter}${process.env.PATH}`,
          TMPDIR: temporary,
        },
      },
    );
    const [calls, options] = await Promise.all([callsIn(programs), optionsIn(programs)]);
    return { calls, left: await readdir(temporary), options, output, status };
  });
  return result;
};

await test("the exit status tells a finding, no finding and no check apart", async (context) => {
  const cases = [
    { npm: fakeNpm({ severity: "high" }), status: FOUND },
    { npm: fakeNpm({ severity: "critical" }), status: FOUND },
    { npm: fakeNpm({ severity: "lowest" }), status: FOUND },
    { npm: fakeNpm({ severity: "not low" }), status: FOUND },
    { npm: fakeNpm({ severity: "moderate" }), status: SUCCESS },
    { npm: SILENT_NPM, status: NOT_CHECKED },
  ];
  await Promise.all(
    cases.map(async ({ npm, status: expected }, index) => {
      await context.test(`case ${index}, status ${expected}`, async () => {
        const { left, output, status } = await runWith({ npm });
        assert.equal(status, expected, output);
        assert.deepEqual(left, []);
      });
    }),
  );
});

await test("no lock file can know the key of the package that is asked about each time", async () => {
  const { output } = await runWith({ npm: fakeNpm({}) });
  const keys = output.match(/(?<=other node_modules\/)\S+/gu) ?? [];
  assert.ok(keys.length > ONE_LOCK_FILE, output);
  const different = new Set(keys);
  assert.equal(different.size, keys.length, output);
});

await test("npm reads no configuration and asks the registry of npm", async () => {
  const { calls } = await runWith({ npm: fakeNpm({}) });
  assert.notDeepEqual(calls, []);
  for (const call of calls) {
    const isAudit = call.includes("audit");
    assert.equal(call.includes("--package-lock-only"), isAudit);
    assert.equal(call.includes("--registry=https://registry.npmjs.org/"), isAudit);
    assert.ok(call.includes(`--fetch-timeout=${REGISTRY_TIMEOUT}`));
    const inside = call.flatMap(
      (argument) => /^--(?<option>[a-z]+)=.*\/temporary\//u.exec(argument)?.groups?.option ?? [],
    );
    const expected = ["userconfig", "globalconfig", "cache"];
    assert.deepEqual(inside, isAudit ? ["prefix", ...expected] : expected);
  }
});

await test("npm works out the installation with the settings of the check, and changes no file", async () => {
  const { options } = await runWith({ npm: fakeNpm({}) });
  assert.notDeepEqual(options, []);
  for (const { cache, path: project, ...others } of options) {
    assert.match(String(cache), /\/temporary\//u);
    assert.ok(String(project).startsWith(REPOSITORY_ROOT));
    assert.deepEqual(others, {
      allowFile: "none",
      allowGit: "none",
      allowRemote: "none",
      packageLock: true,
      packumentCache: { failed: [] },
      registry: "https://registry.npmjs.org/",
      retry: { retries: 0 },
      save: false,
      timeout: REGISTRY_TIMEOUT,
    });
  }
});

// The report of npm calls it so.
const ANOTHER_MAJOR = "isSemVerMajor";
const REPAIRS = [
  { fixAvailable: true, line: "    repair: npm audit fix --package-lock-only" },
  { fixAvailable: false, line: "    repair: none is known to npm" },
  {
    fixAvailable: { [ANOTHER_MAJOR]: true, name: "own", version: "2.0.0" },
    line: "    repair: install own 2.0.0, which is another major version",
  },
];

await test("the report says what npm proposes, and which package brings the vulnerability", async (context) => {
  await Promise.all(
    REPAIRS.map(async ({ fixAvailable, line }) => {
      await context.test(line.trim(), async () => {
        const { output } = await runWith({ npm: fakeNpm({ fixAvailable, via: ["inner"] }) });
        assert.ok(output.includes(`    through inner\n${line}\n`), output);
      });
    }),
  );
});

await test("an npm that does not say where it is installed fails, with what it printed", async () => {
  const npm = "#!/bin/sh\necho broken >&2\n";
  const { output, status } = await runWith({ npm });
  assert.equal(status, NOT_CHECKED, output);
  assert.ok(output.includes("where it is installed. It printed:\nbroken\n"), output);
});

await test("an npm that would run the scripts of a repository is not used", async () => {
  const version = "11.9.0";
  const fakes = { "global/npm/package.json": JSON.stringify({ version }), npm: fakeNpm({}) };
  const { options, output, status } = await runWith(fakes);
  assert.equal(status, NOT_CHECKED, output);
  assert.ok(output.includes(`npm ${version} does not know all options`), output);
  assert.deepEqual(options, []);
});

await test("an answer that names only another package is not used", async () => {
  const npm = fakeNpm({}).replace("control: { nodes: control }, ", "");
  const { output, status } = await runWith({ npm });
  assert.equal(status, NOT_CHECKED, output);
  assert.ok(output.includes("npm audit did not report the vulnerable package"), output);
});

await test("a list of lock files from a Git that fails is not used", async () => {
  const { calls, output, status } = await runWith({ git: BROKEN_GIT, npm: fakeNpm({}) });
  assert.equal(status, NOT_CHECKED, output);
  assert.ok(output.includes("Git does not list the files"), output);
  assert.deepEqual(calls, []);
});

await test("the workflow checks every pull request, and main every day", async () => {
  const source = await readFile(path.join(WORKFLOWS_PATH, "audit.yml"), "utf8");
  const { jobs, on: events } =
    /** @type {{ readonly jobs: { readonly audit: { readonly permissions: unknown, readonly steps: readonly { readonly run?: string }[] } }, readonly on: Readonly<Record<string, unknown>> }} */ (
      parse(source)
    );
  // Without paths and branches: a required check that does not start blocks the merge for ever.
  assert.deepEqual(events.pull_request, {
    types: ["opened", "synchronize", "reopened", "ready_for_review"],
  });
  assert.deepEqual(events.schedule, [{ cron: "41 3 * * *" }]);
  assert.deepEqual(jobs.audit.permissions, { contents: "read" });
  assert.deepEqual(
    jobs.audit.steps.flatMap(({ run }) => run ?? []),
    ["node scripts/audit.mjs"],
  );
});
