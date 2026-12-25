// Tests of scripts/entries.mjs through scripts/audit.mjs, against a fake registry: the command `npm ci` believes what an entry of the lock file states about a package, so it has to state what the registry states.
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import { NOT_CHECKED, audit } from "#scripts/audit.mjs";
import { VERSION, VULNERABLE, startRegistry } from "./audit-registry.mjs";
import { lockFileWith, withCheckout } from "./audit-checkout.mjs";
import assert from "node:assert/strict";
import { test } from "node:test";

const [LOCK_FILE] = LOCK_FILES;
// The registry answers as it does without a failure.
const { MISSING } = /** @type {Readonly<Record<string, undefined>>} */ ({});

// What a lock file can state about a package so that npm installs it on no computer, on some only, without another package, or with a program of another name.
const FORGED = {
  bin: { [VULNERABLE]: "index.js" },
  bundleDependencies: ["other"],
  cpu: ["none"],
  engines: { npm: "0.0.1" },
  hasInstallScript: true,
  inBundle: true,
  libc: ["musl"],
  optionalDependencies: { other: VERSION },
  os: ["none"],
};

await test("a field that the registry does not state fails", async (context) => {
  using registry = await startRegistry("high");
  await Promise.all(
    Object.entries(FORGED).map(async ([field, value]) => {
      await context.test(field, async () => {
        const text = lockFileWith("tool", { [field]: value });
        await withCheckout({ [LOCK_FILE]: text }, async (root) => {
          const { lines, status } = await audit(root, registry.address);
          assert.equal(status, NOT_CHECKED);
          const reason = `node_modules/tool: the registry states no ${field}`;
          assert.ok(lines.join("\n").includes(reason), lines.join("\n"));
        });
      });
    }),
  );
});

// The system of this computer, because npm refuses a package that cannot run here.
const STATED = {
  bin: "./index.js",
  engines: { node: ">=1" },
  libc: ["glibc"],
  os: [process.platform],
};

await test("the fields that the registry states have to be there, as npm writes them", async () => {
  using registry = await startRegistry("high", MISSING, { [`tool@${VERSION}`]: STATED });
  const fields = ["deprecated", "devOptional", "extraneous", "funding", "license"];
  const notes = Object.fromEntries(
    [...fields, "optional", "peer"].map((field) => /** @type {const} */ ([field, true])),
  );
  // An older npm does not write the field libc.
  const { libc, ...others } = { ...STATED, bin: { tool: "index.js" }, ...notes };
  assert.deepEqual(libc, STATED.libc);
  await withCheckout({ [LOCK_FILE]: lockFileWith("tool", others) }, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, SUCCESS, lines.join("\n"));
  });
  await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, NOT_CHECKED);
    const reason = `node_modules/tool: the registry states os ${JSON.stringify(STATED.os)}`;
    assert.ok(lines.join("\n").includes(reason), lines.join("\n"));
  });
});
