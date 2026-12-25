// Tests of scripts/home-folder-check.mjs on real repositories; tests/home-folder-submodules.test.mjs has those with a submodule. tests/home-folder-places.test.mjs and tests/home-folder-reviews.test.mjs test the workflows that run it, and tests/home-folder-hooks.test.mjs the hooks.
import { EMPTY_LENGTH, HOME_FOLDER, SUCCESS } from "#scripts/settings.mjs";
import {
  FOUND,
  NOT_CHECKED,
  PERSON,
  SECRET,
  check,
  commit,
  expectFinding,
  git,
  stage,
  withRepository,
} from "./home-folder-repository.mjs";
import { rm, symlink, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
import { test } from "node:test";
import { withDirectory } from "./setup-fakes.mjs";

const BYTE_ORDER_MARK_CODE = 0xfe_ff;
// Git keeps an object in a folder with the first two characters of its name.
const OBJECT_FOLDER_LENGTH = 2;
const BYTE_ORDER_MARK = String.fromCodePoint(BYTE_ORDER_MARK_CODE);
const PLACEHOLDER = "<home folder>";

await test("the pattern finds every form of the path of a home folder", () => {
  const found = [
    SECRET,
    `file://${SECRET}`,
    ["", "home", PERSON, "project"].join("/"),
    ["", "home", "élise"].join("/"),
    ["", "home", "_service"].join("/"),
    ["C:", "Users", PERSON].join("\\"),
    String.raw`c:\\users\\${PERSON}`,
    ["C:", "Users", PERSON].join("/"),
    SECRET.replaceAll("/", "-"),
    ["~/.claude/projects/", "home", "person", "project"].join("-"),
    SECRET.replaceAll("/", String.raw`\/`),
    ["", "Users", "", PERSON].join("/"),
    ["", "home", "", "", PERSON].join(String.raw`\/`),
    ["C:", "Users"].join("\\") + ["", "", PERSON].join("/"),
    encodeURIComponent(["", "home", "", PERSON].join("/")),
    encodeURIComponent(SECRET),
    encodeURIComponent(SECRET).replaceAll("%2F", "%2f"),
    encodeURIComponent(["", "home", "élise"].join("/")),
    encodeURIComponent(["", "home", "élise"].join("/")).toLowerCase(),
    encodeURIComponent(["C:", "Users", PERSON].join("\\")),
    encodeURIComponent(`"${["c:", "users", PERSON].join("\\")}`).toLowerCase(),
    ["C:", "Users", PERSON].join("%5C"),
    ["c%3a", "users", PERSON].join("%2f"),
    ["c%3A", "users", PERSON].join("/"),
    ["c:", "users", PERSON].join(String.raw`\/`),
    ["c:", "users", PERSON].join("//"),
    encodeURIComponent(["file:///c:", "users", PERSON].join("//")),
    JSON.stringify(`\n${["c:", "users", PERSON].join("//")}`),
    `"${SECRET.replaceAll("/", "-")}"`,
    `in ${SECRET.replaceAll("/", "-")}`,
    encodeURIComponent(`projects/${SECRET.replaceAll("/", "-")}`),
    JSON.stringify(`projects\n${SECRET.replaceAll("/", "-")}`),
    ["C-", "Users", PERSON].join("-"),
    ["", "mnt", "c", "Users", PERSON].join("-"),
  ];
  assert.deepEqual(
    found.filter((text) => !HOME_FOLDER.test(text)),
    [],
  );
});

await test("the pattern finds no placeholder and no other text", () => {
  const allowed = [
    "/Users/<name>/project",
    "/home/$USER",
    String.raw`\/Users\/<name>`,
    "%2FUsers%2F%3Cname%3E",
    "C%3A%5CUsers%5C%3Cname%3E",
    String.raw`C:\Users\<name>`,
    String.raw`C:\Users\%USERNAME%`,
    "http://users/list",
    encodeURIComponent("http://users/list"),
    encodeURIComponent("http://users/list").toLowerCase(),
    String.raw`http:\/\/users\/list`,
    "/home/%date%",
    "/Users/",
    "~/project",
    "the-home-page",
    "the-Users-guide",
    "--Users-x",
    "scripts/home-folder-check.mjs",
  ];
  assert.deepEqual(
    allowed.filter((text) => HOME_FOLDER.test(text)),
    [],
  );
});

await test("range passes clean commits and says how many it read", async () => {
  await withRepository(async (directory) => {
    await commit(directory, "clean", { "new.txt": "new\n" });
    await rm(path.join(directory, "kept.txt"));
    await commit(directory, "delete a file");
    const { output, status } = await check(directory, ["range", "base", "HEAD"]);
    assert.equal(status, SUCCESS, output);
    assert.match(output, /2 commits and 1 changed files/u);
  });
});

await test("range finds the path in a message", async () => {
  await withRepository(async (directory) => {
    const name = await commit(directory, `title\n\nmeasured in ${SECRET}`);
    await commit(directory, "clean");
    await expectFinding(directory, `${name} the commit message`);
  });
});

await test("range finds the path that a later commit removes", async () => {
  await withRepository(async (directory) => {
    const name = await commit(directory, "add", { "notes.md": SECRET });
    await commit(directory, "remove", { "notes.md": "clean" });
    await expectFinding(directory, `${name} "notes.md"`);
  });
});

await test("range passes once the history is rewritten as the skill pull-requests says", async () => {
  await withRepository(async (directory) => {
    await commit(directory, SECRET, { "notes.md": SECRET });
    await stage(directory, { "notes.md": "clean" });
    await git(directory, ["reset", "--quiet", "--soft", "base"]);
    await commit(directory, "clean");
    const { output, status } = await check(directory, ["range", "base", "HEAD"]);
    assert.equal(status, SUCCESS, output);
    assert.match(output, /1 commits and 1 changed files/u);
  });
});

await test("range finds the path that a merge commit writes", async () => {
  await withRepository(async (directory) => {
    await git(directory, ["switch", "--quiet", "--create", "side"]);
    await commit(directory, "side", { "kept.txt": "side\n" });
    await git(directory, ["switch", "--quiet", "main"]);
    await commit(directory, "main", { "kept.txt": "main\n" });
    await git(directory, ["merge", "--quiet", "--strategy=ours", "--no-commit", "side"]);
    const name = await commit(directory, "merge", { "kept.txt": SECRET });
    await expectFinding(directory, `${name} "kept.txt"`);
  });
});

await test("range finds the path in content that a diff hides", async (context) => {
  const text = `${BYTE_ORDER_MARK}${SECRET}`;
  /**
   * The files of each case.
   * @type {Readonly<Record<string, Readonly<Record<string, string | Buffer>>>>}
   */
  const cases = {
    "ISO-8859-1, a name that begins with a letter outside ASCII": {
      "file.bin": Buffer.from(["", "home", "élise"].join("/"), "latin1"),
    },
    "UTF-16, big endian": { "file.bin": Buffer.from(text, "utf16le").swap16() },
    "UTF-16, little endian": { "file.bin": Buffer.from(text, "utf16le") },
    "a NUL byte": { "file.bin": `\0${SECRET}` },
    "the attribute -diff": { ".gitattributes": "file.bin -diff\n", "file.bin": SECRET },
  };
  await Promise.all(
    Object.entries(cases).map(async ([title, files]) => {
      await context.test(title, async () => {
        await withRepository(async (directory) => {
          const name = await commit(directory, "add", files);
          await expectFinding(directory, `${name} "file.bin"`);
        });
      });
    }),
  );
});

await test("range finds the path in a commit without a parent", async () => {
  await withRepository(async (directory) => {
    await git(directory, ["switch", "--quiet", "--orphan", "other"]);
    const name = await commit(directory, "root", { "notes.md": SECRET });
    await expectFinding(directory, `${name} "notes.md"`);
  });
});

await test("range finds the path in the target of a symbolic link", async () => {
  await withRepository(async (directory) => {
    await symlink(SECRET, path.join(directory, "link"));
    const name = await commit(directory, "link");
    await expectFinding(directory, `${name} "link"`);
  });
});

await test("range finds the path in the name of a file and names its object instead", async () => {
  await withRepository(async (directory) => {
    const file = `saved${SECRET}`;
    const name = await commit(directory, "name", { [file]: "clean" });
    const object = await git(directory, ["rev-parse", `HEAD:${file}`]);
    await expectFinding(directory, `${name} the name of the file with the object ${object}`);
  });
});

await test("range finds the path in a name that begins at the root of the repository", async () => {
  await withRepository(async (directory) => {
    const files = [`Users/${PERSON}/notes.md`, `home/${PERSON}/notes.md`];
    const [first, second] = files;
    const name = await commit(directory, "names", { [first]: "first", [second]: "second" });
    const { output, status } = await check(directory, ["range", "base", "HEAD"]);
    assert.equal(status, FOUND, output);
    const objects = await git(directory, ["rev-parse", ...files.map((file) => `HEAD:${file}`)]);
    assert.deepEqual(
      output.split("\n").filter((line) => line.startsWith("home folder in ")),
      objects
        .split("\n")
        .map((object) => `home folder in ${name} the name of the file with the object ${object}`),
    );
  });
});

await test("range does not pass an incomplete history", async () => {
  await withRepository(async (directory) => {
    await commit(directory, "second");
    const clone = path.join(directory, "clone");
    await git(directory, ["clone", "--quiet", "--depth=1", `file://${directory}`, clone]);
    const shallow = await check(clone, ["range", "HEAD", "HEAD"]);
    assert.equal(shallow.status, NOT_CHECKED, shallow.output);
    assert.match(shallow.output, /history is shallow/u);
    const missing = await check(directory, ["range", "missing", "HEAD"]);
    assert.equal(missing.status, NOT_CHECKED, missing.output);
  });
});

await test("range does not pass when the content of a file is missing", async () => {
  await withRepository(async (directory) => {
    await commit(directory, "add", { "notes.md": SECRET });
    const object = await git(directory, ["rev-parse", "HEAD:notes.md"]);
    const folder = object.slice(EMPTY_LENGTH, OBJECT_FOLDER_LENGTH);
    const file = object.slice(OBJECT_FOLDER_LENGTH);
    await rm(path.join(directory, ".git", "objects", folder, file));
    const { output, status } = await check(directory, ["range", "base", "HEAD"]);
    assert.equal(status, NOT_CHECKED, output);
    assert.ok(output.includes(`the object ${object} is missing`), output);
  });
});

await test("staged reads the staged version and not the one in the folder", async () => {
  await withRepository(async (directory) => {
    await stage(directory, { "kept.txt": SECRET });
    await writeFile(path.join(directory, "kept.txt"), "clean");
    const dirty = await check(directory, ["staged"]);
    assert.equal(dirty.status, FOUND, dirty.output);
    assert.match(dirty.output, /^home folder in "kept\.txt"$/mu);
    await stage(directory, {});
    await writeFile(path.join(directory, "kept.txt"), SECRET);
    const clean = await check(directory, ["staged"]);
    assert.equal(clean.status, SUCCESS, clean.output);
  });
});

await test("staged finds the path in the new name of a renamed file", async () => {
  await withRepository(async (directory) => {
    await rm(path.join(directory, "kept.txt"));
    await stage(directory, { [`saved${SECRET}`]: "kept\n" });
    const { output, status } = await check(directory, ["staged"]);
    assert.equal(status, FOUND, output);
    assert.match(output, /^home folder in the name of the file with the object [\da-f]+$/mu);
  });
});

await test("text names the text and the line, and not the file, whose name can contain the path", async () => {
  await withDirectory(async (directory) => {
    await writeFile(path.join(directory, "clean"), "clean");
    await writeFile(path.join(directory, PERSON), `clean\n${SECRET}\n`);
    const { output, status } = await check(directory, ["text", "clean", PERSON]);
    assert.equal(status, FOUND, output);
    assert.match(output, /^home folder in text 2, line 2$/mu);
    const clean = await check(directory, ["text", "clean"]);
    assert.equal(clean.status, SUCCESS, clean.output);
  });
});

await test("an error of the check names a placeholder in place of the path", async () => {
  await withDirectory(async (directory) => {
    const { output, status } = await check(directory, ["text", `${SECRET}/missing`]);
    assert.equal(status, NOT_CHECKED, output);
    assert.match(output, /ENOENT/u);
    assert.ok(output.includes(`'${PLACEHOLDER}/project/missing'`), output);
  });
});

await test("a wrong command does not pass", async () => {
  await withDirectory(async (directory) => {
    const results = await Promise.all(
      [[], ["text"], ["range", "base"], ["staged", "file"], ["other"], ["text", "missing"]].map(
        async (commandArguments) => check(directory, commandArguments),
      ),
    );
    assert.deepEqual(
      results.filter(({ status }) => status !== NOT_CHECKED),
      [],
    );
  });
});
