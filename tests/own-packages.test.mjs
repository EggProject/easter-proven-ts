// Tests of scripts/own-packages.mjs through scripts/audit.mjs: what a lock file states about the folders of our own packages. The command `npm ci` believes some of it, without a look into the package.json.
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import { MEMBER, checkProject, entryOf, lockFileWith } from "./audit-checkout.mjs";
import { NOT_CHECKED } from "#scripts/audit.mjs";
import { VERSION } from "./audit-registry.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { test } from "node:test";
import { writeFile } from "node:fs/promises";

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

// With the first two npm takes the packages from a lock file in the folder, and without one it installs none that the folder asks for.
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

await test("an entry of our own that states less than its package.json fails", async () => {
  // On a computer that does not fit, npm leaves out an optional folder and what it asks for.
  const { report, status } = await checkProject({}, async (root) => {
    await writeFile(path.join(root, OWN_PACKAGE), JSON.stringify({ ...OWN, os: ["win32"] }));
  });
  assert.equal(status, NOT_CHECKED, report);
  assert.ok(report.includes(`  ${MEMBER}: the package.json states os ["win32"]`), report);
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
