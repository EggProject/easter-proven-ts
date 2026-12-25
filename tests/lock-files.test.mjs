// Tests of scripts/lock-files.mjs through scripts/audit.mjs, against a fake registry: a lock file whose entries do not state what is installed is not taken for one without a vulnerability.
import {
  CONTAINERS,
  LATEST,
  REPAIRED,
  VERSION,
  VULNERABLE,
  addressOf,
  digestOf,
  startRegistry,
} from "./audit-registry.mjs";
import { FOUND, NOT_CHECKED, audit } from "#scripts/audit.mjs";
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import { checkProject, entryOf, lockFileWith, withCheckout } from "./audit-checkout.mjs";
import assert from "node:assert/strict";
import { startServer } from "./fake-server.mjs";
import { test } from "node:test";

const [LOCK_FILE] = LOCK_FILES;
const FIRST = 0;
const VULNERABLE_ADDRESS = addressOf(VULNERABLE, VERSION);
// A field with this value is not written.
const { MISSING } = /** @type {Readonly<Record<string, undefined>>} */ ({});
/**
 * A lock file whose only package has a changed entry.
 * @param {string} reason - The reason why npm audit cannot judge the entry.
 * @param {string} tool - The name of the package.
 * @param {Readonly<Record<string, unknown>>} changes - The fields that differ from what npm writes.
 * @returns {{ readonly reason: string, readonly text: string }} The reason and the text of the lock file.
 */
const changed = (reason, tool, changes) => {
  const text = lockFileWith(tool, changes);
  return { reason: `node_modules/${tool}: ${reason}`, text };
};

const OTHER_FORM = "has to have the version 3 and no other fields than name, version,";
const NOT_KNOWN = "the registry answers 404 for this name and version";
const TOOL_ADDRESS = `the registry states resolved "${addressOf("tool", VERSION)}"`;
const CONTAINER = "it brings other packages with it";
const OTHER_LETTERS = VULNERABLE.toUpperCase();
const HIDDEN_NAME = `./${VULNERABLE}`;
const HIDDEN_VERSION = `${VERSION}.tgz?ignored=`;
const UNJUDGED_LOCK_FILES = {
  "a digest of another package": changed(
    `the registry states integrity "${digestOf("tool", VERSION)}"`,
    "tool",
    { integrity: digestOf(VULNERABLE, VERSION) },
  ),
  "a lock file of npm 6": { reason: OTHER_FORM, text: "{}" },
  "a lock file that is no JSON": { reason: "SyntaxError", text: "{" },
  "a lock file that npm 6 reads in another way": {
    reason: OTHER_FORM,
    text: JSON.stringify({ dependencies: {}, lockfileVersion: 3, packages: {} }),
  },
  "a lock file with a field of nobody": {
    reason: OTHER_FORM,
    text: JSON.stringify({ lockfileVersion: 3, other: {}, packages: {} }),
  },
  "a lock file with an older version": {
    reason: OTHER_FORM,
    text: JSON.stringify({ lockfileVersion: 2, packages: {} }),
  },
  "a lock file without entries": {
    reason: OTHER_FORM,
    text: JSON.stringify({ lockfileVersion: 3 }),
  },
  "a name in other letters": changed(`the registry calls it ${VULNERABLE} ${VERSION}`, "tool", {
    name: OTHER_LETTERS,
    resolved: VULNERABLE_ADDRESS,
  }),
  "a name that the address does not keep": changed(NOT_KNOWN, "tool", {
    name: HIDDEN_NAME,
    resolved: addressOf(HIDDEN_NAME, VERSION),
  }),
  "a package with its own lock file": changed("the registry states no hasShrinkwrap", "tool", {
    hasShrinkwrap: 1,
  }),
  "a package with its own lock file, otherwise spelled": changed(
    "the registry states no _hasShrinkwrap",
    "tool",
    { _hasShrinkwrap: 1 },
  ),
  "a tag instead of a version": changed(
    `the registry calls it ${VULNERABLE} ${REPAIRED}`,
    VULNERABLE,
    { resolved: addressOf(VULNERABLE, REPAIRED), version: LATEST },
  ),
  "a version that the address does not keep": changed(NOT_KNOWN, VULNERABLE, {
    resolved: addressOf(VULNERABLE, HIDDEN_VERSION),
    version: HIDDEN_VERSION,
  }),
  "an address of another package": changed(TOOL_ADDRESS, "tool", { resolved: VULNERABLE_ADDRESS }),
  "an address of another registry": changed(TOOL_ADDRESS, "tool", {
    resolved: `https://registry.example/tool/-/tool-${VERSION}.tgz`,
  }),
  "an address of another version": changed(
    `the registry states resolved "${addressOf(VULNERABLE, REPAIRED)}"`,
    VULNERABLE,
    { version: REPAIRED },
  ),
  "no address": changed(TOOL_ADDRESS, "tool", { resolved: MISSING }),
  "no digest": changed("the registry states integrity", "tool", { integrity: MISSING }),
  "no version": changed(NOT_KNOWN, VULNERABLE, { version: MISSING }),
  ...Object.fromEntries(
    Object.keys(CONTAINERS).map((name) => {
      const lockFile = changed(CONTAINER, name, {});
      return [`the package ${name}`, lockFile];
    }),
  ),
};

await test("a lock file that npm audit cannot judge fails, and not as a finding", async (context) => {
  using registry = await startRegistry("high");
  await Promise.all(
    Object.entries(UNJUDGED_LOCK_FILES).map(async ([name, { reason, text }]) => {
      await context.test(name, async () => {
        await withCheckout({ [LOCK_FILE]: text }, async (root) => {
          const { lines, status } = await audit(root, registry.address);
          assert.equal(status, NOT_CHECKED);
          assert.equal(lines.at(FIRST), `${LOCK_FILE}: NOT CHECKED`);
          assert.ok(lines.join("\n").includes(reason), lines.join("\n"));
        });
      });
    }),
  );
  assert.deepEqual(registry.asked, []);
});

await test("a package under another name is found by its own name", async () => {
  using registry = await startRegistry("high");
  const integrity = digestOf(VULNERABLE, VERSION);
  const changes = { integrity, name: VULNERABLE, resolved: VULNERABLE_ADDRESS };
  await withCheckout({ [LOCK_FILE]: lockFileWith("tool", changes) }, async (root) => {
    const { status } = await audit(root, registry.address);
    assert.equal(status, FOUND);
  });
});

await test("a folder of our own is not taken for the package of the registry with its name", async () => {
  using registry = await startRegistry("high");
  const others = {
    [VULNERABLE]: { version: VERSION },
    [`node_modules/${VULNERABLE}`]: { link: true, resolved: VULNERABLE },
  };
  const files = {
    [LOCK_FILE]: lockFileWith("tool", {}, others),
    [`${VULNERABLE}/package.json`]: "{}",
  };
  await withCheckout(files, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, SUCCESS, lines.join("\n"));
  });
});

// Without a package.json that it can read, npm goes on with what the lock file repeats of it.
await test("an unusable package.json beside the lock file fails", async () => {
  using registry = await startRegistry("high");
  const files = { [LOCK_FILE]: lockFileWith("tool"), "package.json": "{" };
  await withCheckout(files, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, NOT_CHECKED);
    assert.match(lines.join("\n"), /SyntaxError/u);
  });
});

// About a missing package.json of a linked folder npm says nothing, and about one that it cannot read neither.
const BROKEN_FOLDERS = {
  "folder/node_modules/own": "Git has no file folder/node_modules/own/package.json",
  own: "SyntaxError",
};

await test("a linked folder without a usable package.json fails", async (context) => {
  using registry = await startRegistry("high");
  await Promise.all(
    Object.entries(BROKEN_FOLDERS).map(async ([folder, reason]) => {
      await context.test(reason, async () => {
        const link = { link: true, resolved: folder };
        const others = { [folder]: { version: VERSION }, "node_modules/own": link };
        const files = {
          [LOCK_FILE]: lockFileWith("tool", {}, others),
          "own/package.json": "{",
        };
        await withCheckout(files, async (root) => {
          const { lines, status } = await audit(root, registry.address);
          assert.equal(status, NOT_CHECKED, lines.join("\n"));
          assert.ok(lines.join("\n").includes(reason), lines.join("\n"));
        });
      });
    }),
  );
});

await test("a project without a dependency passes", async () => {
  using registry = await startRegistry("high");
  const text = JSON.stringify({ lockfileVersion: 3, packages: { "": { name: "project" } } });
  await withCheckout({ [LOCK_FILE]: text }, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, SUCCESS, lines.join("\n"));
  });
});

// The answers of the registry that say nothing about the package.
const NOTHING = /** @type {unknown} */ (JSON.parse("null"));
const UNUSABLE = {
  "a refusal": { body: {}, status: 403 },
  "a text that is no JSON": { body: "<html>", status: 200 },
  "an answer without the files": { body: { name: "tool" }, status: 200 },
  "an error of the registry": { body: {}, status: 503 },
  "no content": { body: NOTHING, status: 200 },
  "no question in time": { body: {}, status: 408 },
  "too many questions": { body: {}, status: 429 },
};

await test("an unusable answer about a package says that the check can run again", async (context) => {
  await Promise.all(
    Object.entries(UNUSABLE).map(async ([name, answer]) => {
      await context.test(name, async () => {
        const { address, close } = await startServer(() => answer);
        try {
          await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
            const { lines, status } = await audit(root, `${address}/`);
            assert.equal(status, NOT_CHECKED);
            const reason = `The registry gave no usable answer about tool ${VERSION}. Run the check again.`;
            assert.ok(lines.join("\n").includes(reason), lines.join("\n"));
          });
        } finally {
          close();
        }
      });
    }),
  );
});

await test("an answer that the version is none says that npm audit cannot judge it", async () => {
  const { address, close } = await startServer(() => ({ body: {}, status: 405 }));
  try {
    await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
      const { lines, status } = await audit(root, `${address}/`);
      assert.equal(status, NOT_CHECKED);
      assert.ok(lines.join("\n").includes("the registry answers 405"), lines.join("\n"));
    });
  } finally {
    close();
  }
});

await test("the registry is asked once about a package that two lock files have", async () => {
  using registry = await startRegistry("high");
  const files = { [LOCK_FILE]: lockFileWith("tool"), [`other/${LOCK_FILE}`]: lockFileWith("tool") };
  await withCheckout(files, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, SUCCESS, lines.join("\n"));
  });
  // The program npm asks other questions by itself.
  const calls = registry.calls.filter((call) => call.includes("/tool"));
  assert.deepEqual(calls, [`GET /tool/${VERSION}`]);
});

// Packages whose folders are one folder, or another one, on macOS or Windows.
const AMBIGUOUS_LOCATIONS = {
  "a name in other letters": "node_modules/TOOL",
  "a name with a backslash": String.raw`node_modules/tool\..\other`,
  "a name with a period at its end": "node_modules/tool.",
};

await test("a package whose folder another computer takes for another one fails", async (context) => {
  await Promise.all(
    Object.entries(AMBIGUOUS_LOCATIONS).map(async ([name, location]) => {
      await context.test(name, async () => {
        const others = { [location]: { ...entryOf("tool"), name: "tool" } };
        const lockFile = lockFileWith("tool", {}, others);
        const { report, status } = await checkProject({ [LOCK_FILE]: lockFile });
        assert.equal(status, NOT_CHECKED, report);
        assert.ok(report.includes("Another computer can take these paths for others"), report);
        assert.ok(report.includes(location), report);
      });
    }),
  );
});

// The command `npm ci` installs nothing for a linked folder outside of the project. Two such folders can also be one for `npm audit`, which works in another folder, not as deep.
await test("a package inside a linked folder outside of the project fails", async () => {
  const project = { dependencies: { own: "file:../own" }, name: "app" };
  const packages = {
    "": project,
    "../own": { dependencies: { other: VERSION }, version: VERSION },
    "../own/node_modules/other": entryOf("other"),
    "node_modules/own": { link: true, resolved: "../own" },
  };
  const { report, status } = await checkProject({
    [`app/${LOCK_FILE}`]: JSON.stringify({ lockfileVersion: 3, name: "app", packages }),
  });
  assert.equal(status, NOT_CHECKED, report);
  assert.ok(report.includes("these entries are wrong: ../own/node_modules/other"), report);
});
