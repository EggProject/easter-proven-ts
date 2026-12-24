// Tests of scripts/audit.mjs against a fake registry: which results fail, that every tracked lock file is checked, that no setting of npm takes a package out, and that the workflow audit runs on every pull request and every day. npm and Git are the real programs.
import {
  ADVISORY,
  BROKEN,
  OK,
  REPAIRED,
  TITLE,
  VULNERABLE,
  addressOf,
  advisoryOf,
  digestOf,
  lockFileWith,
  startRegistry,
  withCheckout,
} from "./audit-registry.mjs";
import { FOUND, NOT_CHECKED, audit } from "#scripts/audit.mjs";
import {
  LOCK_FILES,
  REPOSITORY_ROOT,
  SCRIPTS_PATH,
  SUCCESS,
  VULNERABLE_PACKAGE,
  WORKFLOWS_PATH,
} from "#scripts/settings.mjs";
import { readFile, rm } from "node:fs/promises";
import assert from "node:assert/strict";
import { parse } from "yaml";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

const [LOCK_FILE, SHRINKWRAP] = LOCK_FILES;
const FIRST = 0;
const LAST = -1;
const PACKAGE_FOLDER = "node_modules/";

await test("a development tool with a known vulnerability of a high severity fails", async () => {
  using registry = await startRegistry("high");
  await withCheckout({ [LOCK_FILE]: lockFileWith(VULNERABLE) }, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, FOUND);
    const report = [
      `${LOCK_FILE}: 1 packages, 1 with a known vulnerability`,
      `  high: ${VULNERABLE} <${REPAIRED} (node_modules/${VULNERABLE})`,
      `    high: ${TITLE}, ${ADVISORY}`,
      `    repair: install ${VULNERABLE} ${REPAIRED}`,
    ];
    assert.deepEqual(lines.slice(FIRST, report.length), report);
    assert.match(lines.at(LAST) ?? "", /pull-requests\/SKILL\.md/u);
  });
});

await test("a moderate vulnerability is shown and does not fail", async () => {
  using registry = await startRegistry("moderate");
  await withCheckout({ [LOCK_FILE]: lockFileWith(VULNERABLE) }, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, SUCCESS);
    assert.ok(lines.includes(`    moderate: ${TITLE}, ${ADVISORY}`), lines.join("\n"));
  });
});

await test("packages without a known vulnerability pass", async () => {
  using registry = await startRegistry("critical");
  await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
    const result = await audit(root, registry.address);
    const lines = [`${LOCK_FILE}: 1 packages, 0 with a known vulnerability`];
    assert.deepEqual(result, { lines, status: SUCCESS });
  });
});

const FAILURES = {
  "an answer that is no JSON": { body: "<html>", status: OK },
  "an answer that names no vulnerability": { body: {}, status: OK },
  "an answer that says nothing": { body: "null", status: OK },
  "an internal error": { body: {}, status: BROKEN },
};

await test("a registry without a usable answer fails, and not as a finding", async (context) => {
  await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
    await Promise.all(
      Object.entries(FAILURES).map(async ([name, failure]) => {
        await context.test(name, async () => {
          using registry = await startRegistry("high", failure);
          const { lines, status } = await audit(root, registry.address);
          assert.equal(status, NOT_CHECKED);
          assert.equal(lines.at(FIRST), `${LOCK_FILE}: NOT CHECKED`);
        });
      }),
    );
  });
});

await test("a registry that cannot be reached fails, and not as a finding", async () => {
  const registry = await startRegistry("high");
  registry[Symbol.dispose]();
  await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
    const { status } = await audit(root, registry.address);
    assert.equal(status, NOT_CHECKED);
  });
});

await test("a severity that npm does not know fails", async () => {
  using registry = await startRegistry("severe");
  await withCheckout({ [LOCK_FILE]: lockFileWith(VULNERABLE) }, async (root) => {
    const { status } = await audit(root, registry.address);
    assert.equal(status, FOUND);
  });
});

await test("a severity that npm does not know fails beside a tolerated one", async () => {
  const advisories = [advisoryOf("moderate"), { ...advisoryOf("severe"), id: 2 }];
  const body = { [VULNERABLE]: advisories, [VULNERABLE_PACKAGE.name]: [advisoryOf("critical")] };
  using registry = await startRegistry("moderate", { body, status: OK });
  await withCheckout({ [LOCK_FILE]: lockFileWith(VULNERABLE) }, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, FOUND, lines.join("\n"));
  });
});

await test("the package that is asked about each time is found in a lock file too", async () => {
  using registry = await startRegistry("high");
  const { name, version } = VULNERABLE_PACKAGE;
  const integrity = digestOf(name, version);
  const changes = { integrity, resolved: addressOf(name, version), version };
  await withCheckout({ [LOCK_FILE]: lockFileWith(name, changes) }, async (root) => {
    const { status } = await audit(root, registry.address);
    assert.equal(status, FOUND);
  });
});

// Each of them alone makes a plain "npm audit" pass over a vulnerable development tool.
const HARMFUL_SETTINGS = [
  "audit-level=none",
  "offline=true",
  "omit=dev",
  "only=prod",
  "production=true",
  "workspace=member",
  "workspaces=true",
];

await test(
  "no .npmrc of the checkout takes a package out",
  { concurrency: true },
  async (context) => {
    using registry = await startRegistry("high");
    await Promise.all(
      HARMFUL_SETTINGS.map(async (setting) => {
        await context.test(setting, async () => {
          const files = { ".npmrc": `${setting}\n`, [LOCK_FILE]: lockFileWith(VULNERABLE) };
          await withCheckout(files, async (root) => {
            const { status } = await audit(root, registry.address);
            assert.equal(status, FOUND);
          });
        });
      }),
    );
  },
);

await test("no variable of the environment takes a package out", async (context) => {
  using registry = await startRegistry("high");
  const files = { [LOCK_FILE]: lockFileWith(VULNERABLE) };
  await withCheckout(files, async (root) => {
    const program = `
      import { audit } from ${JSON.stringify(pathToFileURL(path.join(SCRIPTS_PATH, "audit.mjs")))};
      const { status } = await audit(${JSON.stringify(root)}, ${JSON.stringify(registry.address)});
      process.exitCode = status;`;
    const harmful = [
      ["NODE_ENV", "production"],
      ["npm_config_omit", "dev"],
    ];
    await Promise.all(
      harmful.map(async ([name, value]) => {
        await context.test(name, async () => {
          const { output, status } = await runCaptured(
            process.execPath,
            ["--input-type=module", "--eval", program],
            { environment: { ...process.env, [name]: value } },
          );
          assert.equal(status, FOUND, output);
        });
      }),
    );
  });
});

await test("every tracked lock file is checked, and no other one", async () => {
  using registry = await startRegistry("high");
  const files = {
    ".gitignore": "ignored/\n",
    [LOCK_FILE]: lockFileWith("tool"),
    [`examples/new/${LOCK_FILE}`]: lockFileWith(VULNERABLE),
    [`ignored/${LOCK_FILE}`]: "{",
    [`older/${SHRINKWRAP}`]: lockFileWith("older-tool"),
  };
  await withCheckout(files, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, FOUND);
    assert.deepEqual(
      lines.flatMap((line) => /^(?<file>\S+): \d+ packages/u.exec(line)?.groups?.file ?? []),
      [`examples/new/${LOCK_FILE}`, `older/${SHRINKWRAP}`, LOCK_FILE],
    );
    assert.deepEqual(
      new Set(registry.asked),
      new Set(["older-tool", "tool", VULNERABLE, VULNERABLE_PACKAGE.name]),
    );
  });
});

await test("a checkout without a lock file fails", async () => {
  using registry = await startRegistry("high");
  await withCheckout({ "package.json": "{}" }, async (root) => {
    await assert.rejects(audit(root, registry.address), /Git names no lock file/u);
  });
});

await test("a lock file that cannot be read does not hide a finding", async () => {
  using registry = await startRegistry("high");
  const files = { [LOCK_FILE]: lockFileWith(VULNERABLE), [`gone/${LOCK_FILE}`]: "{}" };
  await withCheckout(files, async (root) => {
    await rm(path.join(root, "gone", LOCK_FILE));
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, NOT_CHECKED);
    assert.ok(lines.includes(`gone/${LOCK_FILE}: NOT CHECKED`), lines.join("\n"));
    assert.ok(lines.includes(`    high: ${TITLE}, ${ADVISORY}`), lines.join("\n"));
  });
});

/**
 * The content of a lock file, as far as it is read here.
 * @typedef {{ readonly packages: Readonly<Record<string, { readonly link?: boolean, readonly version: string }>> }} LockFile
 */

/**
 * The external packages of a lock file as the fake registry knows them.
 * @param {string} text - The lock file.
 * @returns {string} The lock file without our own packages, and with the digests of the fake registry.
 */
const withFakeDigests = (text) => {
  const lockFile = /** @type {LockFile} */ (JSON.parse(text));
  const external = Object.entries(lockFile.packages)
    .filter(([location, { link }]) => location.startsWith(PACKAGE_FOLDER) && link !== true)
    .map(([location, locked]) => {
      const name = location.split(PACKAGE_FOLDER).at(LAST) ?? "";
      const integrity = digestOf(name, locked.version);
      return /** @type {const} */ ([location, { ...locked, integrity }]);
    });
  return JSON.stringify({ ...lockFile, packages: { "": {}, ...Object.fromEntries(external) } });
};

await test("the registry is asked about the development tools of this repository", async () => {
  using registry = await startRegistry("high");
  const [project, lockFile] = await Promise.all(
    ["package.json", LOCK_FILE].map(async (file) =>
      readFile(path.join(REPOSITORY_ROOT, file), "utf8"),
    ),
  );
  await withCheckout({ [LOCK_FILE]: withFakeDigests(lockFile) }, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, SUCCESS, lines.join("\n"));
  });
  const { devDependencies } =
    /** @type {{ readonly devDependencies: Readonly<Record<string, string>> }} */ (
      JSON.parse(project)
    );
  const asked = new Set(registry.asked);
  const missing = Object.keys(devDependencies).filter((name) => !asked.has(name));
  assert.deepEqual(missing, []);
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
