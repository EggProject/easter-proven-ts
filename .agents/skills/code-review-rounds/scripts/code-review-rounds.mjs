// Refuses the fourth and every later code-review of a branch while code changed since the last run and no commit names the common cause.
import { execFileSync, spawnSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { hostname, tmpdir } from "node:os";
import path from "node:path";

const FREE_RUNS = 3;
const input = JSON.parse(readFileSync(0, "utf8"));
writeFileSync(path.join(tmpdir(), "code-review-rounds-trial.log"), `${new Date().toISOString()} ${JSON.stringify(input.tool_input)} ${input.cwd}\n`, { flag: "a" });
// Only for the trial: a refusal shows also a hook that runs on another machine than the repository.
if (input.tool_input?.skill === "keybindings-help") {
  process.stderr.write(`HOOK TRIAL: refused on purpose. host ${hostname()}, folder ${input.cwd}\n`);
  process.exit(2);
}
if (input.tool_input.skill !== "code-review") process.exit(0);

// The plugin belongs to an account, so it also runs in projects without this rule: there it does nothing.
const top = spawnSync("git", ["-C", input.cwd, "rev-parse", "--show-toplevel"], { encoding: "utf8" });
if (top.status !== 0) process.exit(0);
const repository = top.stdout.trim();
const rule = path.join(repository, ".agents/skills/pull-requests/SKILL.md");
if (!existsSync(rule) || !readFileSync(rule, "utf8").includes("Common cause: ")) process.exit(0);

const git = (...parameters) => execFileSync("git", ["-C", repository, ...parameters], { encoding: "utf8" }).trim();
const branch = git("branch", "--show-current");
const head = git("rev-parse", "HEAD");
const folder = path.resolve(repository, git("rev-parse", "--git-common-dir"), "code-review-runs");
const file = path.join(folder, `${encodeURIComponent(branch)}.json`);
// A branch that starts again under the same name after its merge does not contain the old commits, so their runs do not count.
const commits = new Set(git("rev-list", "HEAD").split("\n"));
const runs = (existsSync(file) ? JSON.parse(readFileSync(file, "utf8")) : []).filter((run) => commits.has(run));

if (runs.length >= FREE_RUNS) {
  const range = `${runs.at(-1)}..${head}`;
  const code = git("log", "--first-parent", "--no-merges", "--format=", "--name-only", range, "--", ".", ":(exclude)*.md");
  if (code !== "" && !/^Common cause: \S.*$/m.test(git("log", "--first-parent", "--format=%B", range))) {
    process.stderr.write(
      `Run ${runs.length + 1} of code-review does not start: code changed since the last run, and no commit since then names the common cause. Read the findings of all ${runs.length} runs together, find the cause they share, and repair it in every place. State it in the message of that commit: "Common cause: <the cause>", or "Common cause: none, <why the findings have nothing in common>".\n`,
    );
    process.exit(2);
  }
}
mkdirSync(folder, { recursive: true });
writeFileSync(file, JSON.stringify([...runs, head]));
