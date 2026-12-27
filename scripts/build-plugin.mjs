// Builds the plugin, as ttsc does it for a project that uses it, into the cache where the fixtures and the examples find it. What an earlier version of the plugin left there goes first, because Turborepo stores the whole folder as the result of the task.
import { FIXTURES_PATH, PLUGIN_CACHE_PATH, TTSC_PATH } from "./settings.mjs";
import path from "node:path";
import { rm } from "node:fs/promises";
import { runInherited } from "./child-process.mjs";

// Any project that uses the plugin does.
const PROJECT_PATH = path.join(FIXTURES_PATH, "steel-thread-fixed");

await rm(path.join(PLUGIN_CACHE_PATH, "plugins"), { force: true, recursive: true });
process.exitCode = await runInherited(
  process.execPath,
  [TTSC_PATH, "prepare", "--cwd", PROJECT_PATH],
  { environment: process.env },
);
