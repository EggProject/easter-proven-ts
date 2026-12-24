// Tests of findAmbiguousPaths in scripts/lock-files.mjs through scripts/audit.mjs: a path that another computer can take for the path of another file.
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import { lockFileWith, withCheckout } from "./audit-checkout.mjs";
import assert from "node:assert/strict";
import { audit } from "#scripts/audit.mjs";
import { runCaptured } from "#scripts/child-process.mjs";
import { startRegistry } from "./audit-registry.mjs";
import { test } from "node:test";

const [LOCK_FILE] = LOCK_FILES;
const UNUSED_REGISTRY = "http://127.0.0.1/";

/**
 * Makes Git track an empty file that is not on the disk, where another spelling of its path can stand for the same file.
 * @param {string} root - The checkout.
 * @param {string} file - The path of the file.
 */
const track = async (root, file) => {
  const script = `git update-index --add --cacheinfo "100644,$(git hash-object -w --stdin < /dev/null),${file}"`;
  const { output, status } = await runCaptured("sh", ["-c", script], { directory: root });
  assert.equal(status, SUCCESS, output);
};

// Another computer can read each of these files as another one. For macOS the long s is an s, the sign of the unit kelvin is a k, and the two spellings of the sharp s are the same. Windows leaves out a period and a space at the end of a name, reads a colon and a backslash as signs of its own, and gives a long name a short one with a tilde.
const LONG_S = "\u{17F}";
const KELVIN = "\u{212A}";
const SHARP_S = "\u{DF}";
const CAPITAL_SHARP_S = "\u{1E9E}";
const OTHER_SPELLINGS = [
  "folder/NPM-SHRINKWRAP.JSON",
  `npm-${LONG_S}hrinkwrap.json`,
  `folder/pac${KELVIN}age.json`,
  ".NPMRC",
  `stra${SHARP_S}e/file`,
  `stra${CAPITAL_SHARP_S}e/file`,
  "folder./file",
  "folder/package.json.",
  "folder/package.json ",
  "folder/package.json:stream",
  String.raw`folder\package.json`,
  "folder/PACKAG~1.JSO",
];

await test("a path that another computer can take for another one fails", async (context) => {
  await Promise.all(
    OTHER_SPELLINGS.map(async (name) => {
      await context.test(name, async () => {
        await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
          await track(root, name);
          await assert.rejects(audit(root, UNUSED_REGISTRY), (error) => {
            assert.ok(String(error).endsWith(`can take these paths for others: ${name}`));
            return true;
          });
        });
      });
    }),
  );
});

await test("two paths that differ only in the case of letters fail", async () => {
  await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
    await track(root, "folder/first");
    await track(root, "Folder/second");
    await assert.rejects(audit(root, UNUSED_REGISTRY), /for others: Folder, folder$/u);
  });
});

await test("a path that every computer reads as itself passes", async () => {
  using registry = await startRegistry("high");
  await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
    await track(root, "app/@slot/(group)/[...id]/A-b_c+1.test.tsx");
    const { status } = await audit(root, registry.address);
    assert.equal(status, SUCCESS);
  });
});
