// Tests of the steps of the workflows title and release, which install their tools here as on GitHub: the title that semantic-release can read passes, and on a repository without the network the version that follows from the titles on main is tagged and published. tests/release.test.mjs tests what they rest on.
import {
  EMPTY_LENGTH,
  EXECUTABLE_MODE,
  REPOSITORY_ADDRESS,
  REPOSITORY_ROOT,
  SUCCESS,
} from "#scripts/settings.mjs";
import { FAKE_GH, REPOSITORY_NAME } from "./fake-github.mjs";
import { INSTALL_STEP, git, releaseStep, runStep, withRepository } from "./release-history.mjs";
import { readFile, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
import { test } from "node:test";
import { withDirectory } from "./setup-fakes.mjs";

/**
 * @typedef {import("./release-history.mjs").Repository} Repository
 */

/**
 * The commits since version 0.2.2, the version they make, and what its notes contain.
 * @typedef {{ readonly messages: readonly string[], readonly notes: readonly string[], readonly version: string }} ReleaseCase
 */

const FAILURE = 1;
const TITLE_REFUSED = 3;
const PARTS = 2;
const REPAIR = "Publish the missing release of the latest tag";
const RELEASE = "Tag and publish the next version";

/**
 * Every reference of the remote: its branches, its tags and its notes.
 * @param {Repository} repository - The repository.
 * @returns {Promise<Readonly<Record<string, string>>>} The commits, by the name of the reference.
 */
const remoteReferences = async (repository) => {
  const output = await git(repository, ["ls-remote", "origin", "refs/*"]);
  return Object.fromEntries(
    output.split("\n").map((line) => {
      const [commit, reference] = line.split("\t", PARTS);
      return [reference, commit];
    }),
  );
};

/**
 * Runs steps of the workflow, one after the other, and expects that they succeed.
 * @param {Repository} repository - The repository.
 * @param {readonly string[]} names - The names of the steps.
 * @returns {Promise<string>} What they print.
 */
const succeed = async (repository, names) => {
  const [name, ...rest] = names;
  const { output, status } = await releaseStep(repository, name);
  assert.equal(status, SUCCESS, output);
  return rest.length === EMPTY_LENGTH ? output : `${output}${await succeed(repository, rest)}`;
};

/**
 * What the fake of gh wrote.
 * @param {Repository} repository - The repository.
 * @param {"FAKE_CALLS" | "FAKE_NOTES" | "FAKE_RELEASES"} variable - The variable with the path of the file.
 * @returns {Promise<string>} The text without the empty lines at its end.
 */
const written = async (repository, variable) => {
  const text = await readFile(repository.environment[variable] ?? "", "utf8");
  return text.trim();
};

/**
 * Compares the references of the remote after a release: its tag stands on the newest commit of main, semantic-release adds its note, and nothing else changes.
 * @param {Repository} repository - The repository.
 * @param {Readonly<Record<string, string>>} before - The references before the release.
 * @param {string} version - The version of the release.
 * @returns {Promise<void>} When they are compared.
 */
const expectReferences = async (repository, before, version) => {
  const { [`refs/notes/semantic-release-v${version}`]: note, ...others } =
    await remoteReferences(repository);
  assert.ok(note, "the note of semantic-release is missing");
  assert.deepEqual(others, { ...before, [`refs/tags/v${version}`]: before["refs/heads/main"] });
};

/**
 * The notes of a release without the date in their heading, which is the day of the publication.
 * @param {string} notes - The notes.
 * @returns {string} The notes with a word in the place of the date.
 */
const withoutDate = (notes) => notes.trim().replace(/ \(\d{4}-\d{2}-\d{2}\)$/mu, " (date)");

/**
 * Releases a history and compares the tag, the release and its notes.
 * @param {Repository} repository - The repository.
 * @param {ReleaseCase} expected - What has to come out.
 * @returns {Promise<void>} When everything is compared.
 */
const expectRelease = async (repository, { notes, version }) => {
  const before = await remoteReferences(repository);
  const output = await succeed(repository, [RELEASE]);
  await expectReferences(repository, before, version);
  assert.deepEqual(repository.gitHub.writes, [`POST /repos/${REPOSITORY_NAME}/releases`]);
  const [{ body, ...release }] = repository.gitHub.releases;
  assert.partialDeepStrictEqual(release, { prerelease: false, tag_name: `v${version}` });
  const missing = [...notes, `/compare/v0.2.2...v${version}`].filter(
    (note) => !body.includes(note),
  );
  assert.deepEqual(missing, [], body);
  assert.match(output, /Loaded plugin "publish" from "@semantic-release\/github"/u);
  // The plugin that would publish to npm.
  assert.doesNotMatch(output, /semantic-release\/npm/u);
};

const installation = await runStep("release", INSTALL_STEP, {
  directory: REPOSITORY_ROOT,
  environment: process.env,
});
assert.equal(installation.status, SUCCESS, installation.output);

/**
 * Runs the check of the workflow title.
 * @param {string} title - The title that GitHub gives.
 * @returns {Promise<{ readonly output: string, readonly status: number }>} What it prints and its exit status.
 */
const checkTitle = async (title) => {
  const result = await withDirectory(async (directory) => {
    await writeFile(path.join(directory, "gh"), FAKE_GH, { mode: EXECUTABLE_MODE });
    const environment = {
      FAKE_CALLS: path.join(directory, "calls"),
      FAKE_RELEASES: path.join(directory, "releases"),
      FAKE_TITLE: title,
      GITHUB_REPOSITORY: REPOSITORY_NAME,
      NUMBER: "17",
      PATH: `${directory}${path.delimiter}${process.env.PATH ?? ""}`,
    };
    const options = { directory: REPOSITORY_ROOT, environment };
    return runStep("title", "Check the title as a commit message", options);
  });
  return result;
};

await test(
  "the workflow title accepts valid titles, and refuses those that semantic-release cannot read or whose subject breaks the rules of commitlint",
  { concurrency: true },
  async (context) => {
    /**
     * The titles and the exit status of the check.
     * @type {[string, number][]}
     */
    const titles = [
      ["feat: prove more", SUCCESS],
      ["fix(prover)!: keep -0 out (#29)", SUCCESS],
      ["revert: prove more", SUCCESS],
      ['docs: quote "$(exit 7)" and `exit 7`; exit 7', SUCCESS],
      ["Prove more", TITLE_REFUSED],
      ["feature: prove more", TITLE_REFUSED],
      ["feat prove more", TITLE_REFUSED],
      ["feat:prove more", TITLE_REFUSED],
      ["fix(prover): Update.", TITLE_REFUSED],
      ["fix: CP200 is less", TITLE_REFUSED],
      ['Revert "feat: prove more"', TITLE_REFUSED],
    ];
    await Promise.all(
      titles.map(async ([title, expected]) => {
        await context.test(title, async () => {
          const { output, status } = await checkTitle(title);
          assert.equal(status, expected, output);
        });
      }),
    );
  },
);

/**
 * The cases by their title.
 * @type {Record<string, ReleaseCase>}
 */
const cases = {
  "a breaking change in a footer": {
    messages: ["refactor(types): rename a type\n\nBREAKING CHANGE: the old name is gone"],
    notes: ["BREAKING CHANGES", "the old name is gone"],
    version: "0.3.0",
  },
  "a breaking change of a type without releases": {
    messages: ["docs!: drop a promise"],
    notes: ["BREAKING CHANGES", "drop a promise"],
    version: "0.3.0",
  },
  "a feature": {
    messages: ["feat(prover): prove more (#30)"],
    notes: ["### Features", "**prover:** prove more", `[#30](${REPOSITORY_ADDRESS}/issues/30)`],
    version: "0.3.0",
  },
  "a fix": { messages: ["fix: keep -0 out"], notes: ["### Bug Fixes"], version: "0.2.3" },
  "a paragraph in the body that looks like a title": {
    messages: ["fix: keep -0 out\n\nfeat: prove more"],
    notes: ["keep -0 out"],
    version: "0.2.3",
  },
  "a performance improvement": {
    messages: ["perf: ask the solver less"],
    notes: ["### Performance Improvements"],
    version: "0.2.3",
  },
  "a revert": { messages: ["revert: prove more"], notes: ["### Reverts"], version: "0.2.3" },
  "several commits in one push": {
    messages: ["fix: keep -0 out", "docs: describe it", "feat: prove more", "fix: read a file"],
    notes: ["keep -0 out", "prove more", "read a file"],
    version: "0.3.0",
  },
};

await test(
  "the version of a release follows from the titles since the latest one",
  { concurrency: true },
  async (context) => {
    await Promise.all(
      Object.entries(cases).map(async ([title, expected]) => {
        await context.test(title, async () => {
          await withRepository(
            { messages: expected.messages, released: "0.2.2" },
            async (repository) => expectRelease(repository, expected),
          );
        });
      }),
    );
  },
);

await test("a change without an effect for users releases nothing", async () => {
  const types = ["docs", "build", "refactor", "test", "ci", "style", "chore"];
  const messages = types.map((type) => `${type}: change a thing`);
  await withRepository({ messages, released: "0.2.2" }, async (repository) => {
    const before = await remoteReferences(repository);
    assert.match(await succeed(repository, [RELEASE]), /no new version is released/u);
    assert.deepEqual(await remoteReferences(repository), before);
    assert.deepEqual(repository.gitHub.writes, []);
  });
});

await test("a tag that is no version does not count", async () => {
  const history = {
    later: ["perf: ask the solver less"],
    messages: ["fix: keep -0 out"],
    released: "0.2.2",
    tagged: "0.2.3",
  };
  await withRepository(history, async (repository) => {
    await git(repository, ["tag", "vnext"]);
    await git(repository, ["tag", "v1.0.0-rc.1"]);
    await git(repository, ["push", "--quiet", "--tags"]);
    await succeed(repository, [REPAIR, RELEASE]);
    assert.equal(await written(repository, "FAKE_RELEASES"), "v0.2.3");
    assert.deepEqual(
      repository.gitHub.releases.map(({ tag_name: tag }) => tag),
      ["v0.2.4"],
    );
  });
});

await test("a run behind main leaves the release to the run of the newer commit", async () => {
  const messages = ["fix: keep -0 out", "feat: prove more"];
  await withRepository({ messages, released: "0.2.2" }, async (repository) => {
    await git(repository, ["reset", "--quiet", "--hard", "HEAD^"]);
    const before = await remoteReferences(repository);
    assert.match(await succeed(repository, [RELEASE]), /is behind the remote one/u);
    assert.deepEqual(await remoteReferences(repository), before);
  });
});

await test("the next run publishes the release a stopped run left out, with the same notes except for the date", async () => {
  const messages = ["feat: prove more (#30)", "fix: keep -0 out\n\nBREAKING CHANGE: -0 is refused"];
  await withRepository({ messages, released: "0.2.2" }, async (repository) => {
    repository.gitHub.refuseReleases();
    const stopped = await releaseStep(repository, RELEASE);
    assert.equal(stopped.status, FAILURE, stopped.output);
    const references = await remoteReferences(repository);
    // The second repair finds nothing to do.
    await succeed(repository, [REPAIR, RELEASE, REPAIR]);
    assert.deepEqual(await remoteReferences(repository), references);
    assert.deepEqual(
      repository.gitHub.releases.map(({ body }) => withoutDate(body)),
      [withoutDate(await written(repository, "FAKE_NOTES"))],
    );
    assert.equal(
      await written(repository, "FAKE_CALLS"),
      "release view v0.3.0\nrelease create v0.3.0 --verify-tag --title v0.3.0 --notes-file -\nrelease view v0.3.0",
    );
  });
});

await test("the repair stops when GitHub gives no answer", async () => {
  const history = { messages: ["fix: keep -0 out"], released: "0.2.2", tagged: "0.2.3" };
  await withRepository(history, async (repository) => {
    const { output, status } = await releaseStep(repository, REPAIR, { FAKE_OUTAGE: "1" });
    assert.equal(status, FAILURE, output);
    assert.match(output, /Cannot read the release of v0\.2\.3: HTTP 503/u);
    assert.equal(await written(repository, "FAKE_CALLS"), "release view v0.2.3");
  });
});
