import { RECORDING, SOLVER_FILE, differentQueries, report, withoutRunScript } from "../count-solver-steps.mjs";
import { chmodSync, cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { spawn, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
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
// A run that is not stopped would wait for the fake container that hangs, so the test fails after this time.
const LIMITED = { timeout: 60_000 };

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
    setTimeout(() => {}, 90_000);
    // It ends a while after the signal, and until then its container can still appear.
    process.on("SIGTERM", () => setTimeout(() => { make("container", name); process.exit(143); }, 300));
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
  const start = (behaviour, environment = {}) => {
    const child = spawn(process.execPath, [script, "--temporary", temporary, "HEAD~1", "HEAD"], {
      cwd: path.join(repository, "scripts"),
      env: {
        ...process.env,
        FAKE_OBJECTS: objects,
        FAKE_RUN: JSON.stringify(behaviour),
        PATH: `${programs}${path.delimiter}${process.env.PATH}`,
        ...environment,
      },
    });
    context.after(() => child.kill("SIGKILL"));
    return child;
  };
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
  const options = [...readFileSync(script, "utf8").matchAll(/(?<name>[\w[\]]+): \{ type:/gu)].map(({ groups }) => groups.name);
  assert.ok(options.includes("temporary"));
  // The script gives [IN_CONTAINER] only to its own copy in the container.
  for (const option of options.filter((name) => name !== "[IN_CONTAINER]")) {
    assert.ok(help.stdout.includes(`--${option}`), option);
  }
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

test("the report names a query that both commits ask and z3 answers differently", () => {
  const text = report([
    { commit: "1111", result: result(query("a", 5, "unsat", "one"), query("b", 9, "sat", "one"), query("c", 2, "sat", "one")) },
    { commit: "2222", result: result(query("a", 500, "unsat", "one"), query("b", 9, "unknown", "one"), query("c", 2, "sat", "one")) },
  ]);
  for (const line of [
    "| only in the change | 0 | 0 | 0 |",
    "| in both, with other steps or another answer: in the base | 2 | 14 | 0 |",
    "| in both, with other steps or another answer: in the change | 2 | 509 | 1 |",
  ]) {
    assert.ok(text.split("\n").includes(line), `${line}\n---\n${text}`);
  }
});

test("the plugin starts z3 in one place only, so the recording misses no query", () => {
  const folder = path.join(root, "packages", "plugin", "go");
  const starts = readdirSync(folder, { recursive: true })
    // The check for brittle proofs is no part of the plugin.
    .filter((file) => file.endsWith(".go") && !file.endsWith("_test.go") && !file.startsWith(path.join("internal", "brittleness") + path.sep))
    .flatMap((file) => [...readFileSync(path.join(folder, file), "utf8").matchAll(/exec\.Command|os\.StartProcess/gu)].map(() => file));
  assert.deepEqual(starts, [path.join("smt", "solver.go")]);
});

test("both commits are counted from copies, and nothing is left", async (context) => {
  const { assertNothingLeft, base, change, finish, start } = sandbox(context);
  const done = await finish(start({ base: printed(query("a", 5, "sat", "one")), change: printed(query("a", 5, "sat", "one")) }));
  assert.equal(done.status, 0, done.stderr);
  assert.ok(done.stdout.includes(`Base: ${base} `) && done.stdout.includes(`Change: ${change} `), done.stdout);
  assertNothingLeft();
});

test("a failure on one side stops the other one, and nothing is left", LIMITED, async (context) => {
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

const waitForContainers = async (objects, child) => {
  const containers = () => readdirSync(objects).filter((name) => name.startsWith("container.easter"));
  while (containers().length < 2 && child.exitCode === null) {
    await sleep(20);
  }
};

test("SIGHUP, SIGINT and SIGTERM end the run, and nothing is left", LIMITED, async (context) => {
  for (const [signal, status] of [
    ["SIGHUP", 129],
    ["SIGINT", 130],
    ["SIGTERM", 143],
  ]) {
    const { assertNothingLeft, finish, objects, start } = sandbox(context);
    const child = start({ base: ["hang"], change: ["hang"] });
    const finished = finish(child);
    await waitForContainers(objects, child);
    child.kill(signal);
    // A second signal must not end the clean-up halfway.
    await sleep(50);
    child.kill(signal);
    const done = await finished;
    assert.equal(done.status, status, done.stderr);
    assertNothingLeft();
  }
});

test("a closed output ends the run with an error, and nothing is left", LIMITED, async (context) => {
  const answer = printed(query("a", 5, "sat", "one"));
  for (const [behaviour, closed] of [
    [{ base: answer, change: answer }, ["stdout"]],
    [{ base: answer, change: ["hang"] }, ["stderr"]],
  ]) {
    const { assertNothingLeft, finish, start } = sandbox(context);
    const child = start(behaviour);
    for (const stream of closed) {
      child[stream].destroy();
    }
    const done = await finish(child);
    assert.equal(done.status, 1, done.stderr);
    assertNothingLeft();
  }
});

test("a commit without the container script is named, and nothing is left", LIMITED, async (context) => {
  const { assertNothingLeft, change, finish, git, start } = sandbox(context);
  git("rm", "--quiet", "scripts/container.mjs");
  git("commit", "--quiet", "--message", "no container");
  const done = await finish(start({ base: ["hang"], change: ["hang"] }));
  assert.equal(done.status, 1);
  assert.match(done.stderr, /the commit [\da-f]+ has no scripts\/container\.mjs/u);
  assert.ok(!done.stderr.includes(`${change} has no`));
  assertNothingLeft();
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
  for (const file of ["ttsc-diagnostics.mjs", "settings.mjs", "child-process.mjs"]) {
    cpSync(path.join(root, "scripts", file), path.join(place, "scripts", file));
  }
  // The fake check writes the answers the fixture names, as the recording does, prints its output and ends with its status.
  write(
    "node_modules/ttsc/lib/launcher/ttsc.js",
    `const { readFileSync, writeFileSync } = require("node:fs");
const fixture = process.argv.at(-1);
const { answers, output, status } = JSON.parse(readFileSync(fixture + "/fake.json", "utf8"));
for (const [digest, answer] of Object.entries(answers)) writeFileSync(process.env.SOLVER_STEPS_DIRECTORY + "/" + digest, answer);
console.log(output);
if (fixture.endsWith("installed")) console.log(readFileSync(require("node:path").join(fixture, "..", "node_modules", "price-tools", "index.js"), "utf8"));
if (fixture.endsWith("markers")) console.log(readFileSync(fixture + "/marked.txt").toString("hex"));
process.exitCode = status;
`,
  );
  write("packages/plugin/go/solvers/binaries.json", JSON.stringify({ z3: { version: "5.5.0" } }));
  const fixture = (name, answers, { check = {}, hasByteMarkers = false, output = "", packages, status = check.exit ?? 0 } = {}) => {
    write(`tests/fixtures/${name}/expect.json`, JSON.stringify({ check: { diagnostics: [], exit: 0, ...check }, hasByteMarkers, packages }));
    write(`tests/fixtures/${name}/fake.json`, JSON.stringify({ answers, output, status }));
  };
  const call = () => spawnSync(process.execPath, [script, "--in-container"], { cwd: place, encoding: "utf8" });
  const wrong = { diagnostics: [{ code: "CP100", file: "src/a.ts", line: 4 }], exit: 2 };
  const reported = "src/a.ts:4:10 - error TS100: [CP100] not proven";
  const answers = { a: 'unsat\n(:reason-unknown "")\n(:rlimit 12)\n', b: 'unknown\n(:reason-unknown "max. resource limit exceeded")\n(:rlimit 700)\n' };
  fixture("proven", { a: 'unsat\n(:reason-unknown "")\n(error "no model")\n(:rlimit 12)\n' });
  fixture("wrong", answers, { check: wrong, output: reported.replace("error", "\u{1B}[31merror\u{1B}[0m") });
  fixture("memory", { m: '(error "out of memory")\n' });
  fixture("crashing", {}, { check: { crashes: "panic: nil", exit: 2 }, output: "panic: nil" });
  write("tests/fixtures/markers/marked.txt", "a{{ED A0 80}}b");
  fixture("markers", {}, { check: { crashes: "61eda08062", exit: 0 }, hasByteMarkers: true });
  fixture("installed", {}, {
    check: { crashes: "the code of the package", diagnostics: [{ code: "CP100", file: "../node_modules/price-tools/index.js", line: 4 }], exit: 2 },
    output: reported.replace("src/a.ts", "../node_modules/price-tools/index.js"),
    packages: { "price-tools": { "index.js": "// the code of the package" } },
  });
  const done = call();
  assert.equal(done.status, 0, done.stderr);
  const counted = JSON.parse(done.stdout.split(MARK)[1]);
  assert.equal(counted.version, "5.5.0");
  assert.deepEqual(
    counted.queries.map((found) => `${found.fixture} ${found.digest} ${found.steps} ${found.answer}`).toSorted(),
    ["memory m 0 unknown", "proven a 12 unsat", "wrong a 12 unsat", "wrong b 700 unknown"],
  );
  // Each of these has asked only a part of its queries, most of them with the expected status.
  const { a } = answers;
  for (const incomplete of [
    { check: wrong, output: "panic: no space left on device" },
    { check: wrong, output: `${reported}\n  - error TS900: [CP900] the solver failed: cannot allocate memory` },
    { check: wrong, output: reported.replace(":4:", ":5:") },
    { check: { crashes: "panic: nil", exit: 2 }, output: "panic: no space left on device" },
    { check: wrong, output: reported, status: 1 },
    { check: { exit: 0 }, hasByteMarkers: true, status: 2 },
  ]) {
    fixture("broken", { a }, incomplete);
    const broken = call();
    assert.equal(broken.status, 1, JSON.stringify(incomplete));
    assert.match(broken.stderr, /the check of broken did not end as its expect\.json says/u);
    assert.equal(broken.stdout, "");
  }
  fixture("broken", { c: 'sat\n(:reason-unknown "")\n' });
  assert.match(call().stderr, /no answer with steps to the query c of broken/u);
});

test("the recording asks for the steps, keeps the answer and gives the plugin the rest", (context) => {
  // The Go toolchain that npm ci installs with ttsc, or the one of the computer.
  const bundled = path.join(root, "node_modules", "@ttsc", `${process.platform}-${process.arch}`, "bin", "go", "bin", "go");
  const go = existsSync(bundled) ? bundled : "go";
  if (spawnSync(go, ["version"]).status !== 0) {
    assert.ok(!process.env.CI, "Go is missing in the CI");
    context.skip("Go is not installed");
    return;
  }
  const place = realpathSync(mkdtempSync(path.join(tmpdir(), "count-solver-steps-test-")));
  context.after(() => rmSync(place, { force: true, recursive: true }));
  mkdirSync(path.join(place, "smt"));
  mkdirSync(path.join(place, "recorded"));
  writeFileSync(path.join(place, "go.mod"), "module recording\n\ngo 1.21\n");
  writeFileSync(path.join(place, "smt", "recording.go"), RECORDING);
  // In place of z3: it answers with the steps only when it was asked for them last.
  writeFileSync(
    path.join(place, "smt", "solver.go"),
    `package smt

import (
	"errors"
	"strings"
)

func runScriptUnrecorded(path, script string) (string, error) {
	if path == "" {
		return "", errors.New("no solver")
	}
	if !strings.HasSuffix(script, "\\n(get-info :rlimit)\\n") {
		return "not asked", nil
	}
	if strings.HasPrefix(script, "(memory)") {
		return "(error \\"out of memory\\")", nil
	}
	return "sat\\n((text \\"(:rlimit 7)\\"))\\n(:rlimit 42)\\n", nil
}

func Ask(path, script string) (string, error) { return runScript(path, script) }
`,
  );
  writeFileSync(
    path.join(place, "main.go"),
    `package main

import (
	"fmt"

	"recording/smt"
)

func main() {
	for _, question := range [][2]string{{"z3", "(first)\\n"}, {"z3", "(second)\\n"}, {"z3", "(memory)\\n"}, {"", "(third)\\n"}} {
		fmt.Println(smt.Ask(question[0], question[1]))
	}
}
`,
  );
  const recorded = path.join(place, "recorded");
  const done = spawnSync(go, ["run", "."], {
    cwd: place,
    encoding: "utf8",
    env: { ...process.env, GOFLAGS: "", GOTOOLCHAIN: "local", GOWORK: "off", SOLVER_STEPS_DIRECTORY: recorded },
  });
  assert.equal(done.status, 0, done.stderr);
  const answer = 'sat\n((text "(:rlimit 7)"))\n';
  assert.equal(done.stdout, `${answer} <nil>\n${answer} <nil>\n(error "out of memory") <nil>\n no solver\n`);
  const digests = ["(first)\n", "(second)\n"].map((text) => createHash("sha256").update(text).digest("hex"));
  const outOfMemory = createHash("sha256").update("(memory)\n").digest("hex");
  assert.deepEqual(readdirSync(recorded).toSorted(), [...digests, outOfMemory].toSorted());
  assert.equal(readFileSync(path.join(recorded, outOfMemory), "utf8"), '(error "out of memory")');
  for (const digest of digests) {
    assert.equal(readFileSync(path.join(recorded, digest), "utf8"), `${answer}(:rlimit 42)\n`);
  }
});
