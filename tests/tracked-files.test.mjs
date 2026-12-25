// Tests of scripts/tracked-files.mjs through scripts/audit.mjs: a path that another computer can take for the path of another file, and a file of npm that is not the same on every computer.
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import { MEMBER, checkProject, lockFileWith, withCheckout } from "./audit-checkout.mjs";
import { NOT_CHECKED, audit } from "#scripts/audit.mjs";
import { VERSION, startRegistry } from "./audit-registry.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";
import { writeFile } from "node:fs/promises";

const [LOCK_FILE] = LOCK_FILES;
const UNUSED_REGISTRY = "http://127.0.0.1/";

/**
 * Runs a script of the shell in a checkout.
 * @param {string} root - The checkout.
 * @param {string} script - The script.
 */
const runScript = async (root, script) => {
  const { output, status } = await runCaptured("sh", ["-c", script], { directory: root });
  assert.equal(status, SUCCESS, output);
};

/**
 * Makes Git track an empty file that is not on the disk, where another spelling of its path can stand for the same file.
 * @param {string} root - The checkout.
 * @param {string} file - The path of the file.
 */
const track = async (root, file) => {
  await runScript(
    root,
    `git update-index --add --cacheinfo "100644,$(git hash-object -w --stdin < /dev/null),${file}"`,
  );
};

// Another computer can read each of these files as another one. For macOS the long s is an s, the sign of the unit kelvin is a k, and the two spellings of the sharp s are the same. Windows leaves out a period and a space at the end of a name, reads a colon and a backslash as signs of its own, and gives a long name a short one with a tilde.
const LONG_S = "\u{17F}";
const KELVIN = "\u{212A}";
const SHARP_S = "\u{DF}";
const CAPITAL_SHARP_S = "\u{1E9E}";
const OTHER_SPELLINGS = [
  "folder/NPM-SHRINKWRAP.JSON",
  "folder/Package.json",
  `npm-${LONG_S}hrinkwrap.json`,
  `folder/pac${KELVIN}age.json`,
  ".NPMRC",
  `stra${SHARP_S}e/file`,
  `stra${CAPITAL_SHARP_S}e/file`,
  "folder./file",
  "folder/package.json.",
  "folder/package.json ",
  " package.json",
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

// For a package.json that npm cannot read it takes what the lock file states, and says nothing. The target of a symbolic link can be missing on another computer, and Git for Windows can write the link as a text.
const CHANGED_FILES = {
  "a folder that is a link": {
    file: `${MEMBER}/package.json`,
    script: `mv ${MEMBER} honest && ln -s honest ${MEMBER} && git add --all`,
  },
  "a lock file that is a link": {
    file: LOCK_FILE,
    script: `mv ${LOCK_FILE} honest && ln -s honest ${LOCK_FILE} && git add --all`,
  },
  "a package.json beside the lock file that is a link": {
    file: "package.json",
    script: "mv package.json honest && ln -s honest package.json && git add --all",
  },
  "a package.json of a folder that is a link": {
    file: `${MEMBER}/package.json`,
    script: `mv ${MEMBER}/package.json honest && ln -s ../honest ${MEMBER}/package.json && git add --all`,
  },
  "a package.json that Git does not track": {
    file: `${MEMBER}/package.json`,
    script: `git rm --cached --quiet ${MEMBER}/package.json`,
  },
};

await test("a file that is not the same on every computer fails", async (context) => {
  await Promise.all(
    Object.entries(CHANGED_FILES).map(async ([name, { file, script }]) => {
      await context.test(name, async () => {
        const { report, status } = await checkProject({}, async (root) => {
          await runScript(root, script);
        });
        assert.equal(status, NOT_CHECKED, report);
        assert.ok(report.includes(`Git has no file ${file}, or a symbolic link`), report);
      });
    }),
  );
});

await test("a file that can be executed is a file", async () => {
  const { report, status } = await checkProject({}, async (root) => {
    await runScript(root, `git update-index --chmod=+x ${MEMBER}/package.json`);
  });
  assert.equal(status, SUCCESS, report);
});

// The content of a file that has an attribute depends on the programs of the computer, for example on the encodings that its iconv knows.
const ATTRIBUTE_FILES = [".gitattributes", "folder/.gitattributes", ".GitAttributes"];

await test("a file with attributes of Git fails", async (context) => {
  await Promise.all(
    ATTRIBUTE_FILES.map(async (name) => {
      await context.test(name, async () => {
        await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
          await track(root, name);
          await assert.rejects(audit(root, UNUSED_REGISTRY), (error) => {
            assert.ok(String(error).endsWith(`attributes of Git, so none is allowed: ${name}`));
            return true;
          });
        });
      });
    }),
  );
});

// The commit of a submodule, which nobody reads here.
const COMMIT = "1111111111111111111111111111111111111111";
const INSTALLED_FILES = [
  "node_modules/tool/index.js",
  "member/node_modules/tool/package.json",
  "member/Node_Modules/tool/index.js",
];

// The command `npm ci` does not empty the folder of a linked package. What Git has there is used, and no lock file names it.
await test("a file in a folder of npm fails", async (context) => {
  await Promise.all(
    INSTALLED_FILES.map(async (name) => {
      await context.test(name, async () => {
        await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
          await track(root, name);
          await assert.rejects(audit(root, UNUSED_REGISTRY), (error) => {
            assert.ok(String(error).endsWith(`what Git has in the folders of npm: ${name}`));
            return true;
          });
        });
      });
    }),
  );
});

await test("a submodule fails, because its lock files are not in this repository", async () => {
  await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
    const link = `160000,${COMMIT},other`;
    const { output, status } = await runCaptured(
      "git",
      ["update-index", "--add", "--cacheinfo", link],
      { directory: root },
    );
    assert.equal(status, SUCCESS, output);
    await assert.rejects(audit(root, UNUSED_REGISTRY), (error) => {
      assert.ok(String(error).endsWith("so their lock files are not checked: other"));
      return true;
    });
  });
});

// The name in other letters is the path of a folder, but Git has no such folder. The computers that ignore the case of the letters find one.
/**
 * What a project names as workspaces, and the reason that the check gives.
 * @type {Readonly<Record<string, readonly [unknown, string]>>}
 */
const OTHER_WORKSPACES = {
  "a folder in other letters": [["MEMBER"], "Git has no file MEMBER/package.json"],
  "a folder outside": [["../member"], "so another computer can find other folders: ../member"],
  "a list in an object": [
    { packages: [MEMBER] },
    'so another computer can find other folders: {"packages":["member"]}',
  ],
  "a pattern": [[MEMBER, "mem*"], "so another computer can find other folders: mem*"],
  "a pattern with a path that Git can have": [
    ["[member]"],
    "so another computer can find other folders: [member]",
  ],
  "an exception": [[MEMBER, "!other"], "so another computer can find other folders: !other"],
};

await test("a workspace that is not the path of a folder in Git fails", async (context) => {
  await Promise.all(
    Object.entries(OTHER_WORKSPACES).map(async ([name, [workspaces, reason]]) => {
      await context.test(name, async () => {
        const project = { devDependencies: { tool: VERSION }, workspaces };
        const { report, status } = await checkProject({ "package.json": JSON.stringify(project) });
        assert.equal(status, NOT_CHECKED, report);
        assert.ok(report.includes(reason), report);
      });
    }),
  );
});

await test("a pattern in the lock file fails", async () => {
  const { report, status } = await checkProject({}, async (root) => {
    await writeFile(
      path.join(root, LOCK_FILE),
      lockFileWith("tool").replace(`["${MEMBER}"]`, '["mem*"]'),
    );
  });
  assert.equal(status, NOT_CHECKED, report);
  assert.ok(report.includes(`the package.json states workspaces ["${MEMBER}"]`), report);
});

await test("an entry for a folder that Git does not have fails, although no link leads to it", async () => {
  const others = { [`${MEMBER}/OTHER`]: { name: "other", version: VERSION } };
  const files = { [`${MEMBER}/other/package.json`]: "{}" };
  const { report, status } = await checkProject(files, async (root) => {
    await writeFile(path.join(root, LOCK_FILE), lockFileWith("tool", {}, others));
  });
  assert.equal(status, NOT_CHECKED, report);
  assert.ok(report.includes(`Git has no file ${MEMBER}/OTHER/package.json`), report);
});

await test("a workspace in a folder of another folder passes", async () => {
  const folder = "area/second-tool.1";
  const others = {
    [folder]: { version: VERSION },
    "node_modules/second-tool.1": { link: true, resolved: folder },
  };
  const { report, status } = await checkProject({
    [LOCK_FILE]: lockFileWith("tool", {}, others),
    [`${folder}/package.json`]: "{}",
    "package.json": JSON.stringify({
      devDependencies: { tool: VERSION },
      workspaces: [MEMBER, folder],
    }),
  });
  assert.equal(status, SUCCESS, report);
});
