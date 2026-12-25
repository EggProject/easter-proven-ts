// Tests of scripts/own-packages.mjs through scripts/audit.mjs: what a lock file states about the folders of our own packages. The command `npm ci` believes some of it, without a look into the package.json.
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import { MEMBER, checkProject, entryOf, lockFileWith } from "./audit-checkout.mjs";
import { REPAIRED, VERSION, addressOf, digestOf } from "./audit-registry.mjs";
import { readFile, writeFile } from "node:fs/promises";
import { NOT_CHECKED } from "#scripts/audit.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { test } from "node:test";

const [LOCK_FILE] = LOCK_FILES;
const OWN_PACKAGE = `${MEMBER}/package.json`;
const LINK_LOCATION = `node_modules/${MEMBER}`;
const LINK = { link: true, resolved: MEMBER };
const OWN = { version: VERSION };

/**
 * Checks a project whose lock file is written by hand after npm would have written it.
 * @param {Readonly<Record<string, import("./audit-checkout.mjs").Entry>>} entries - The entries that differ.
 * @returns {Promise<string>} The report.
 */
const reportAbout = async (entries) => {
  const { report, status } = await checkProject({}, async (root) => {
    await writeFile(path.join(root, LOCK_FILE), lockFileWith("tool", {}, entries));
  });
  assert.equal(status, NOT_CHECKED, report);
  return report;
};

// With one of the two marks of a shrinkwrap `npm ci` accepts a lock file without the packages that the folder asks for. With _hasShrinkwrap it takes them from a lock file in the folder; without one there, and with hasShrinkwrap alone, it installs none of them.
const FORGED = {
  _hasShrinkwrap: true,
  bundleDependencies: ["tool"],
  hasShrinkwrap: true,
  os: ["none"],
};

await test("an entry of our own that states more than its package.json fails", async (context) => {
  await Promise.all(
    Object.entries(FORGED).map(async ([field, value]) => {
      await context.test(field, async () => {
        const report = await reportAbout({ [MEMBER]: { ...OWN, [field]: value } });
        assert.ok(report.includes(`  ${MEMBER}: the package.json states no ${field}`), report);
        const linked = await reportAbout({ [LINK_LOCATION]: { ...LINK, [field]: value } });
        assert.ok(linked.includes(`  ${LINK_LOCATION}: npm states no ${field}`), linked);
      });
    }),
  );
});

// On a computer that does not fit, npm leaves out an optional folder and what it asks for.
await test("an entry of our own that states less than its package.json fails", async (context) => {
  await Promise.all(
    ["libc", "os"].map(async (field) => {
      await context.test(field, async () => {
        const { report, status } = await checkProject({}, async (root) => {
          await writeFile(path.join(root, OWN_PACKAGE), JSON.stringify({ ...OWN, [field]: ["a"] }));
        });
        assert.equal(status, NOT_CHECKED, report);
        assert.ok(report.includes(`  ${MEMBER}: the package.json states ${field} ["a"]`), report);
      });
    }),
  );
});

const EXAMPLE_FILE = `example/${LOCK_FILE}`;
const EXAMPLE = {
  lockfileVersion: 3,
  name: "example",
  packages: {
    "": { dependencies: { project: "file:.." }, name: "example" },
    "..": {},
    "node_modules/project": { link: true, resolved: ".." },
  },
};
// The program npm writes the name only for a folder that is called otherwise, and the folder of a checkout can have every name.
const NAMES = { "no name": "", "the name": '"name":"project",' };

/**
 * Checks an example that has the project as a dependency.
 * @param {string} name - What the entry of the project states about its name.
 * @returns {ReturnType<typeof checkProject>} The result.
 */
const checkExample = async (name) => {
  const project = { name: "project", version: VERSION };
  const files = {
    [EXAMPLE_FILE]: JSON.stringify(EXAMPLE),
    [LOCK_FILE]: JSON.stringify({ lockfileVersion: 3, name: "project", packages: { "": {} } }),
    "package.json": JSON.stringify(project),
  };
  return checkProject(files, async (root) => {
    const file = path.join(root, EXAMPLE_FILE);
    const text = await readFile(file, "utf8");
    await writeFile(
      file,
      text.replace('"name":"project",', () => name),
    );
  });
};

// For the project itself npm always writes the name.
await test("an entry of the project without its name fails", async () => {
  const { report, status } = await checkProject({}, async (root) => {
    const file = path.join(root, LOCK_FILE);
    const text = await readFile(file, "utf8");
    await writeFile(
      file,
      text.replace('"name":"project","workspaces"', () => '"workspaces"'),
    );
  });
  assert.equal(status, NOT_CHECKED, report);
  assert.ok(report.includes('the package.json states name "project"'), report);
});

await test("the name of the folder of the checkout decides nothing", async (context) => {
  await Promise.all(
    Object.entries(NAMES).map(async ([title, name]) => {
      await context.test(title, async () => {
        const { report, status } = await checkExample(name);
        assert.equal(status, SUCCESS, report);
      });
    }),
  );
  const { report, status } = await checkExample('"name":"other",');
  assert.equal(status, NOT_CHECKED, report);
  assert.ok(report.includes('  ..: the package.json states name "project"'), report);
});

await test("a package.json that npm cannot read fails, because npm goes on with the entry", async () => {
  const entries = { "node_modules/own": { link: true, resolved: "own" }, own: OWN };
  const { report, status } = await checkProject(
    { [LOCK_FILE]: lockFileWith("tool", {}, entries) },
    async (root) => {
      await writeFile(path.join(root, "own/package.json"), "null");
    },
  );
  assert.equal(status, NOT_CHECKED, report);
});

// The program npm expects such a package inside the folder that bundles it, and installs nothing for it.
await test("a package of our own that bundles other packages fails", async (context) => {
  const project = { bundleDependencies: ["tool"], dependencies: { tool: VERSION } };
  const places = { [OWN_PACKAGE]: MEMBER, "package.json": "the root project" };
  await Promise.all(
    Object.entries(places).map(async ([file, place]) => {
      await context.test(place, async () => {
        const { report, status } = await checkProject({ [file]: JSON.stringify(project) });
        assert.equal(status, NOT_CHECKED, report);
        assert.ok(report.includes(`  ${place}: it brings other packages with it`), report);
      });
    }),
  );
});

// In the folder of a workspace npm goes up to the project that names it.
await test("a workspace with a lock file of its own fails, because npm does not read it", async () => {
  const { report, status } = await checkProject({
    [LOCK_FILE]: lockFileWith("tool"),
    [`${MEMBER}/${LOCK_FILE}`]: lockFileWith("tool"),
    "package.json": JSON.stringify({ devDependencies: { tool: VERSION }, workspaces: [MEMBER] }),
  });
  assert.equal(status, NOT_CHECKED, report);
  const reason = `npm does not read the lock files of these workspaces: ${MEMBER}`;
  assert.ok(report.includes(reason), report);
});

await test("an entry of our own without the name that its folder does not have fails", async () => {
  const { report, status } = await checkProject({}, async (root) => {
    await writeFile(path.join(root, OWN_PACKAGE), JSON.stringify({ ...OWN, name: "own" }));
  });
  assert.equal(status, NOT_CHECKED, report);
  assert.ok(report.includes(`  ${MEMBER}: the package.json states name "own"`), report);
});

// The path of the second folder begins like the one of the first, and is not inside of it.
await test("a package in a folder of our own passes", async () => {
  const second = `${MEMBER}-second`;
  const [integrity, resolved] = [digestOf("tool", REPAIRED), addressOf("tool", REPAIRED)];
  const entries = {
    [second]: { dependencies: { tool: REPAIRED }, version: VERSION },
    [`${second}/node_modules/tool`]: { integrity, resolved, version: REPAIRED },
    [`node_modules/${second}`]: { link: true, resolved: second },
  };
  const { report, status } = await checkProject({
    [LOCK_FILE]: lockFileWith("tool", {}, entries),
  });
  assert.equal(status, SUCCESS, report);
});

await test("our own packages pass as npm writes them", async (context) => {
  const others = { "node_modules/other": entryOf("other") };
  await Promise.all(
    [MEMBER, "@scope/second-name"].map(async (name) => {
      await context.test(name, async () => {
        const project = {
          ...OWN,
          dependencies: { other: VERSION },
          engines: { node: ">=1" },
          name,
        };
        const text = lockFileWith("tool", {}, others);
        const { report, status } = await checkProject({
          [LOCK_FILE]: text.replace(LINK_LOCATION, () => `node_modules/${name}`),
          [OWN_PACKAGE]: JSON.stringify(project),
        });
        assert.equal(status, SUCCESS, report);
      });
    }),
  );
});

// The second folder has no entry, and the third one is inside of another folder of our own.
const WRONG_PLACES = [
  "tool/node_modules/other",
  `${MEMBER}/inner/node_modules/other`,
  "own/inner/node_modules/other",
  "node_modules/tool/other",
  "my_node_modules/other",
];

/**
 * Adds a folder of our own, one inside of it, and an entry.
 * @param {string} location - The key of the entry.
 * @param {import("./audit-checkout.mjs").Entry} entry - The entry.
 * @returns {Readonly<Record<string, import("./audit-checkout.mjs").Entry>>} The entries.
 */
const withFolders = (location, entry) => ({ [location]: entry, own: OWN, "own/inner": OWN });

await test("an entry for a folder that npm installs nothing into fails", async (context) => {
  await Promise.all(
    WRONG_PLACES.map(async (location) => {
      await context.test(location, async () => {
        const results = await Promise.all(
          [entryOf("other"), LINK].map(async (entry) => {
            const others = withFolders(location, entry);
            return checkProject({ [LOCK_FILE]: lockFileWith("tool", {}, others) });
          }),
        );
        for (const { report, status } of results) {
          assert.equal(status, NOT_CHECKED, report);
          const reason = `It installs nothing for these entries: ${location}\n`;
          assert.ok(`${report}\n`.includes(reason), report);
        }
      });
    }),
  );
});

// The command `npm ci` installs nothing for a linked folder outside of the project. Two such folders can also be one for `npm audit`, which works in another folder that can lie less deep.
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
  assert.ok(
    report.includes("It installs nothing for these entries: ../own/node_modules/other"),
    report,
  );
});
