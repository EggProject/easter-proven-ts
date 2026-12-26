// The hook of the trial in .agents/skills/hook-trial, with the text that Claude Code gives it. Whether a cloud thread runs the hook, only such a thread shows.
import { REPOSITORY_ROOT } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { readFile } from "node:fs/promises";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

const ALLOWED = 0;
const REFUSED = 2;
const HOOKS_FILE = path.join(REPOSITORY_ROOT, ".agents/skills/hook-trial/hooks/hooks.json");

/**
 * Runs the command of the hook as Claude Code does.
 * @param {string} skill - The skill that is called.
 * @returns {Promise<{ output: string, status: number | null }>} The message and the exit code.
 */
const callSkill = async (skill) => {
  const content = /** @type {{ hooks: { PreToolUse: { hooks: { command: string }[] }[] } }} */ (
    JSON.parse(await readFile(HOOKS_FILE, "utf8"))
  );
  const [{ hooks }] = content.hooks.PreToolUse;
  const [{ command }] = hooks;
  const input = JSON.stringify({ tool_input: { skill }, tool_name: "Skill" });
  const run = await runCaptured("sh", ["-c", command], { input });
  return run;
};

await test("the hook of the trial refuses only the skill that nobody uses", async () => {
  const refused = await callSkill("keybindings-help");
  assert.equal(refused.status, REFUSED);
  assert.match(refused.output, /^HOOK TRIAL: refused on purpose/u);
  const allowed = await callSkill("code-review");
  assert.equal(allowed.status, ALLOWED);
  assert.equal(allowed.output, "");
});
