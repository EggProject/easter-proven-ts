import { SOLVER_FILE, differentQueries, report, withoutRunScript } from "../count-solver-steps.mjs";
import { chmodSync, cpSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { spawn, spawnSync } from "node:child_process";
import { setTimeout as sleep } from "node:timers/promises";
import { once } from "node:events";
import path from "node:path";
import assert from "node:assert/strict";
import { fileURLToPath } from "node:url";
import { test } from "node:test";
import { tmpdir } from "node:os";

const script = fileURLToPath(new URL("../count-solver-steps.mjs", import.meta.url));
const root = path.resolve(import.meta.dirname, "..", "..", "..", "..", "..");
const MARK = "solver-steps-result:";

const query = (digest, steps, answer, fixture) => ({ answer, digest, fixture, steps });
const result = (...queries) => ({ platform: "linux-arm64", queries, version: "5.5.0" });

// The fake docker keeps the names of the objects it made in a folder, one file for each. An object of somebody else stands there from the start. "docker run" checks what the copy holds and then does what FAKE_RUN says for its side.
const FAKE_DOCKER = `#!${process.execPath}
const { appendFileSync, existsSync, readFileSync, readdirSync, rmSync, writeFileSync } = require("node:fs");
const { join, basename } = require("node:path");
const args = process.argv.slice(2);
const objects = process.env.FAKE_OBJECTS;
const after = (option) => args[args.indexOf(option) + 1];
const make = (kind, name) => writeFileSync(join(objects, kind + "." + name), "");
if (args[0] === "buildx") {
  const name = args.at(-1);
  if (args[1] === "inspect" && !existsSync(join(objects, "builder." + name))) {
    console.error('ERROR: no builder "' + name + '" found');
    process.exit(1);
  }
  if (args[1] === "create") make("builder", name);
  if (args[1] === "build") make("image", after("--tag"));
  if (args[1] === "rm") rmSync(join(objects, "builder." + name));
} else if (args[1] === "create") {
  make(args[0], args.at(-1));
} else if (args[1] === "ls") {
  const name = after("--filter").split("=").at(-1);
  if (existsSync(join(objects, args[0] + "." + name))) console.log(name);
} else if (args[1] === "rm") {
  if (process.env.FAKE_STUCK) process.exit(1);
  rmSync(join(objects, args[0] + "." + args.at(-1)));
} else {
  const name = after("--name");
  const copy = after("--volume").split(":")[0];
  const go = join(copy, "packages", "plugin", "go", "smt");
  const recorded = readFileSync(join(go, "recording.go"), "utf8").includes("func runScript(") && !readFileSync(join(go, "solver.go"), "utf8").includes("func runScript(");
  if (!recorded || !existsSync(join(copy, "count-solver-steps.mjs"))) throw new Error("no recording in the copy");
  const [kind, value] = JSON.parse(process.env.FAKE_RUN)[basename(copy)];
  make("container", name);
  console.log("setup output of the container");
  if (kind === "hang") {
    setInterval(() => {}, 1000);
  } else {
    if (kind === "print") console.log(value);
    rmSync(join(objects, "container." + name));
    process.exitCode = kind === "fail" ? 3 : 0;
  }
}
`;

/** A small repository with two commits, a temporary folder and the fake docker. */
const sandbox = (context) => {
  const place = realpathSync(mkdtempSync(path.join(tmpdir(), "count-solver-steps-test-")));
  context.after(() => rmSync(place, { force: true, recursive: true }));
  const [repository, temporary, objects, programs] = ["repository", "temporary", "objects", "bin"].map((name) => {
    mkdirSync(path.join(place, name));
    return path.join(place, name);
  });
  for (const file of ["scripts/container.mjs", "scripts/settings.mjs", "scripts/child-process.mjs", SOLVER_FILE]) {
    cpSync(path.join(root, file), path.join(repository, file));
  }
  writeFileSync(path.join(objects, "container.of-somebody-else"), "");
  writeFileSync(path.join(programs, "docker"), FAKE_DOCKER);
  chmodSync(path.join(programs, "docker"), 0o755);
  const git = (...rest) => {
    const identity = ["-c", "user.name=test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false"];
    const done = spawnSync("git", ["-C", repository, ...identity, ...rest], { encoding: "utf8" });
    assert.equal(done.status, 0, done.stderr);
    return done.stdout.trim();
  };
  git("init", "--quiet");
  git("add", "--all");
  git("commit", "--quiet", "--message", "base");
  git("commit", "--quiet", "--allow-empty", "--message", "change");
  const [change, base] = git("log", "--format=%H").split("\n");
  // What is not committed is not counted, and it stays.
  writeFileSync(path.join(repository, "note.txt"), "note\n");
  const start = (behaviour, environment = {}) =>
    spawn(process.execPath, [script, "--temporary", temporary, "HEAD~1", "HEAD"], {
      cwd: path.join(repository, "scripts"),
      env: {
        ...process.env,
        FAKE_OBJECTS: objects,
        FAKE_RUN: JSON.stringify(behaviour),
        PATH: `${programs}${path.delimiter}${process.env.PATH}`,
        ...environment,
      },
    });
  const finish = async (child) => {
    const texts = { stderr: "", stdout: "" };
    for (const stream of ["stderr", "stdout"]) {
      child[stream].on("data", (chunk) => {
        texts[stream] += chunk;
      });
    }
    const [status] = await once(child, "close");
    return { ...texts, status };
  };
  const assertNothingLeft = () => {
    assert.deepEqual(readdirSync(objects), ["container.of-somebody-else"]);
    assert.deepEqual(readdirSync(temporary), []);
    assert.equal(git("status", "--porcelain"), "?? note.txt");
    assert.equal(git("worktree", "list").split("\n").length, 1);
  };
  return { assertNothingLeft, base, change, finish, git, objects, repository, start, temporary };
};

const printed = (...queries) => ["print", MARK + JSON.stringify(result(...queries))];

test("the recording fits the solver.go of this repository", () => {
  const source = readFileSync(path.join(root, SOLVER_FILE), "utf8");
  const changed = withoutRunScript(source);
  assert.equal(changed.replace("func runScriptUnrecorded(", "func runScript("), source);
});

test("a solver.go without the expected runScript, or with two, is an error and gives no number", () => {
  const line = "func runScript(path, script string) (string, error) {\n";
  for (const source of ["", "func runScript(script string) (string, error) {\n", line + line]) {
    assert.throws(() => withoutRunScript(source), /the recording does not fit/u);
  }
});

test("the help names the option of a person, and a wrong call explains itself", () => {
  const call = (...rest) => spawnSync(process.execPath, [script, ...rest], { encoding: "utf8" });
  const help = call("--help");
  assert.equal(help.status, 0);
  assert.match(help.stdout, /--temporary[^]*--help/u);
  for (const rest of [[], ["HEAD", "HEAD"], ["--temporary", ".", "HEAD"], ["--temporary", ".", "a", "b", "c"], ["--unknown"]]) {
    const wrong = call(...rest);
    assert.equal(wrong.status, 2, rest.join(" "));
    assert.match(wrong.stderr, /usage: /u);
  }
});

test("a query that several fixtures ask counts once, and two numbers for one query are an error", () => {
  const same = [query("a", 5, "unsat", "one"), query("a", 5, "unsat", "two"), query("b", 7, "sat", "two")];
  const different = differentQueries(result(...same));
  assert.deepEqual([...different.keys()], ["a", "b"]);
  assert.deepEqual(different.get("a").fixtures, ["one", "two"]);
  assert.throws(() => differentQueries(result(...same, query("b", 8, "sat", "three"))), /not deterministic/u);
  assert.throws(() => differentQueries(result()), /no query was recorded/u);
});

test("the report compares the commits and names what new fixtures add", () => {
  const text = report([
    { commit: "1111", result: result(query("a", 5, "unsat", "one"), query("b", 1000, "unknown", "one")) },
    {
      commit: "2222",
      result: result(query("a", 5, "unsat", "one"), query("c", 20, "sat", "one"), query("d", 3, "sat", "new")),
    },
  ]);
  for (const line of [
    "Base: 1111 (z3 5.5.0, linux-arm64)",
    "| base | 2 | 1,005 | 1 |",
    "| change | 3 | 28 | 0 |",
    "| only in the base | 1 | 1,000 | 1 |",
    "| only in the change | 2 | 23 | 0 |",
    "| of these, asked only by fixtures without a query in the base | 1 | 3 | 0 |",
    "Fixtures without a query in the base: new",
    "| 20 | sat | c | one |",
  ]) {
    assert.ok(text.split("\n").includes(line), `${line}\n---\n${text}`);
  }
});

test("both commits are counted from copies, and nothing is left", async (context) => {
  const { assertNothingLeft, base, change, finish, start } = sandbox(context);
  const done = await finish(start({ base: printed(query("a", 5, "sat", "one")), change: printed(query("a", 5, "sat", "one")) }));
  assert.equal(done.status, 0, done.stderr);
  assert.ok(done.stdout.includes(`Base: ${base} `) && done.stdout.includes(`Change: ${change} `), done.stdout);
  assertNothingLeft();
});

test("a failure on one side stops the other one, and nothing is left", async (context) => {
  for (const [failing, reason] of [
    [["fail"], /failed with the status 3[^]*setup output of the container/u],
    [["print", "no result"], /the container printed no result/u],
  ]) {
    const { assertNothingLeft, finish, start } = sandbox(context);
    const done = await finish(start({ base: ["hang"], change: failing }));
    assert.equal(done.status, 1);
    assert.match(done.stderr, reason);
    assert.equal(done.stdout, "");
    assertNothingLeft();
  }
});

test("a solver.go the recording does not fit starts no container", async (context) => {
  const { assertNothingLeft, finish, git, repository, start } = sandbox(context);
  writeFileSync(path.join(repository, SOLVER_FILE), "package smt\n");
  git("add", SOLVER_FILE);
  git("commit", "--quiet", "--message", "another solver");
  const done = await finish(start({ base: ["hang"], change: ["hang"] }));
  assert.equal(done.status, 1);
  assert.match(done.stderr, /the recording does not fit/u);
  assertNothingLeft();
});

test("SIGINT and SIGTERM end the run, and nothing is left", async (context) => {
  for (const [signal, status] of [
    ["SIGINT", 130],
    ["SIGTERM", 143],
  ]) {
    const { assertNothingLeft, finish, objects, start } = sandbox(context);
    const child = start({ base: ["hang"], change: ["hang"] });
    const finished = finish(child);
    const containers = () => readdirSync(objects).filter((name) => name.startsWith("container.easter"));
    while (containers().length < 2 && child.exitCode === null) {
      await sleep(20);
    }
    child.kill(signal);
    // A second signal must not end the clean-up halfway.
    await sleep(50);
    child.kill(signal);
    const done = await finished;
    assert.equal(done.status, status, done.stderr);
    assertNothingLeft();
  }
});

test("when Docker cannot remove its objects, the copies stay and the command to repeat is printed", async (context) => {
  const { finish, start, temporary } = sandbox(context);
  const answer = printed(query("a", 5, "sat", "one"));
  const done = await finish(start({ base: answer, change: answer }, { FAKE_STUCK: "1" }));
  assert.equal(done.status, 1);
  assert.match(done.stderr, /the clean-up is not complete[^]*container\.mjs clean/u);
  assert.equal(readdirSync(temporary).length, 1);
});

test("in the container every fixture is checked, and an incomplete check is an error", (context) => {
  const place = realpathSync(mkdtempSync(path.join(tmpdir(), "count-solver-steps-test-")));
  context.after(() => rmSync(place, { force: true, recursive: true }));
  const write = (file, text) => {
    mkdirSync(path.dirname(path.join(place, file)), { recursive: true });
    writeFileSync(path.join(place, file), text);
  };
  // The fake check writes the answers the fixture names, as the recording does, and ends with its status.
  write(
    "node_modules/ttsc/lib/launcher/ttsc.js",
    `const { readFileSync, writeFileSync } = require("node:fs");
const fixture = process.argv.at(-1);
const { answers, status } = JSON.parse(readFileSync(fixture + "/fake.json", "utf8"));
for (const [digest, answer] of Object.entries(answers)) writeFileSync(process.env.SOLVER_STEPS_DIRECTORY + "/" + digest, answer);
process.exitCode = status;
`,
  );
  write("packages/plugin/go/solvers/binaries.json", JSON.stringify({ z3: { version: "5.5.0" } }));
  const fixture = (name, answers, { exit = 0, hasByteMarkers = false, status = exit } = {}) => {
    write(`tests/fixtures/${name}/expect.json`, JSON.stringify({ check: { exit }, hasByteMarkers }));
    write(`tests/fixtures/${name}/fake.json`, JSON.stringify({ answers, status }));
  };
  const call = () => spawnSync(process.execPath, [script, "--in-container"], { cwd: place, encoding: "utf8" });
  fixture("proven", { a: 'unsat\n(:reason-unknown "")\n(error "no model")\n(:rlimit 12)\n' });
  fixture("wrong", { a: 'unsat\n(:reason-unknown "")\n(:rlimit 12)\n', b: 'unknown\n(:reason-unknown "max. resource limit exceeded")\n(:rlimit 700)\n' }, { exit: 2 });
  fixture("markers", {}, { exit: 0, hasByteMarkers: true, status: 2 });
  fixture("silent", {});
  const done = call();
  assert.equal(done.status, 0, done.stderr);
  const counted = JSON.parse(done.stdout.split(MARK)[1]);
  assert.equal(counted.version, "5.5.0");
  assert.deepEqual(
    counted.queries.map((found) => `${found.fixture} ${found.digest} ${found.steps} ${found.answer}`).toSorted(),
    ["proven a 12 unsat", "wrong a 12 unsat", "wrong b 700 unknown"],
  );
  fixture("broken", {}, { exit: 2, status: 1 });
  assert.match(call().stderr, /the check of broken ended with the status 1, not with 2/u);
  fixture("broken", { c: 'sat\n(:reason-unknown "")\n' });
  assert.match(call().stderr, /no answer with steps to the query c of broken/u);
});
