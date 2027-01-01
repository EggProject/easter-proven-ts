// The settings of the scripts, of the Node.js tests and of the container: versions, addresses, digests, limits, permissions, names and paths. A setting is a value that can change while the code stays correct. A new one is added here, with a comment that says why it has its value; the other central files, for the plugin and for the examples, are named by CENTRAL_FILES in scripts/settings-checks.mjs. tests/settings.test.mjs finds a repeated name or text; a repeated number under a new name is found only by the review, and so is a new setting under a new name in another file that is no version, web address or digest (docs/wiki/Inside-the-Plugin.md, Settings).
//
// It imports only what Node.js brings, because scripts/container.mjs imports it, and "npm run container" works without the installed packages (README.md, Development). scripts/setup.sh runs before Node.js exists and reads the constants it needs from the lines of this file: such a constant stands on one line, as const NAME = "value"; or, for a number, without the quotation marks.
import path from "node:path";

// The names of the project and where it stands.
const PROJECT_NAME = "easter-proven-ts";
const REPOSITORY_ADDRESS = "https://github.com/EggProject/easter-proven-ts";
const WIKI_ADDRESS = `${REPOSITORY_ADDRESS}/wiki/`;
// The files and the directories of the repository, as the wiki links to them.
const FILES_ADDRESS = `${REPOSITORY_ADDRESS}/blob/main/`;
const DIRECTORIES_ADDRESS = `${REPOSITORY_ADDRESS}/tree/main/`;
// The issues, as the rows of docs/coverage link to them.
const ISSUES_ADDRESS = `${REPOSITORY_ADDRESS}/issues/`;

// Node.js and the linter of the Go code: the newest releases that work here. mise.toml repeats both versions for mise, which installs them, and mise.lock has the digests.
const NODE_VERSION = "26.15.1";
// The npm that comes with this Node.js. Turborepo reads from the field packageManager of package.json which program manages the packages.
const NPM_VERSION = "11.21.3";
const GOLANGCI_LINT_VERSION = "2.16.0";
// The program mise, which scripts/setup.sh downloads: the newest release, with the digests it publishes in SHASUMS256.txt.
const MISE_VERSION = "2026.12.18";
const MISE_RELEASES_ADDRESS = "https://github.com/jdx/mise/releases/download";
// How often scripts/setup.sh repeats a download that failed.
const DOWNLOAD_RETRIES = 3;
// How many milliseconds scripts/build-solver-packages.mjs waits before it tries again.
const DOWNLOAD_RETRY_WAIT = 1000;
const MISE_LINUX_X64_SHA256 = "a893a2fe6f59886986587b6aaa982cd0d7f978eba68b30a5e0959ad564183438";
const MISE_LINUX_ARM64_SHA256 = "e8588cfda7830a6970146e1de6d23dd4d8f5d8ad03c29555df485cec5ab64c67";
// Where scripts/setup.sh puts everything that it installs, from the root of a checkout: Git ignores the directory, so the copy into the container neither brings nor deletes it. scripts/container-entrypoint.sh and .gitignore repeat it.
const TOOLS_DIRECTORY = ".tools";

// The version of the Go language the go.work asks for: the one the modules of ttsc need.
const GO_VERSION = "1.27";
// The version packages/plugin/go/go.mod gives the modules that come with ttsc; no registry has it.
const BUNDLED_MODULE_VERSION = "v0.0.0";
// The Go module of ttsc.
const TTSC_MODULE = "github.com/samchon/ttsc/packages/ttsc";

// The check for known vulnerabilities (scripts/audit.mjs): the registry that npm asks, how many milliseconds one answer of it may take, the names a lock file of npm has, the name of the settings of npm in a project, the severities that do not fail the check, the oldest npm that knows the options allow-file, allow-git and allow-remote, and a package that the registry has to report each time. This version contains malware, so nobody repairs or withdraws its advisory; it is only asked about, never installed.
const REGISTRY_ADDRESS = "https://registry.npmjs.org/";
const REGISTRY_TIMEOUT = 30_000;
const LOCK_FILES = ["package-lock.json", "npm-shrinkwrap.json"];
const NPM_SETTINGS_FILE = ".npmrc";
const GIT_ATTRIBUTES_FILE = ".gitattributes";
const TOLERATED_SEVERITIES = /^(?:info|low|moderate)$/u;
const OLDEST_NPM = "11.14.0";
const VULNERABLE_PACKAGE = { name: "flatmap-stream", version: "0.1.1" };

// The container of the Dockerfile. The label marks what belongs to a checkout, and the digits of a digest tell the checkouts apart: 12, as many as Docker shows of an identifier.
const CONTAINER_LABEL = PROJECT_NAME;
const CONTAINER_DIGEST_LENGTH = 12;
// Without a command the container runs every test.
const CONTAINER_COMMAND = ["npm", "test"];
// Where the container has the checkout and the volume; the Dockerfile and scripts/container-entrypoint.sh repeat both.
const CONTAINER_CHECKOUT_PATH = "/source";
const CONTAINER_VOLUME_PATH = "/workspace";

// How long one generated program of tests/wrong-programs may run, in milliseconds. Each ends in a few; one that takes longer hangs.
const GENERATED_PROGRAM_TIMEOUT = 5000;

// The permissions of the files the scripts and the tests write: everybody reads them, only the owner changes them.
const EXECUTABLE_MODE = 0o755;
const FILE_MODE = 0o644;

// How many lines the test of the examples shows of the end of the output of a command: the longest one of a command that is no bundler has 11 lines, those of Vite and Next.js have 20 and 25.
const SHOWN_LINES = 12;
// How many lines with a diagnostic it shows of the broken variant: a build with Vite prints the whole diagnostic in the first five and then repeats it.
const SHOWN_DIAGNOSTIC_LINES = 6;
// How many characters of a line of code a finding of scripts/settings-checks.mjs shows: a whole line, because Oxfmt breaks a line at 100 characters where it can.
const SHOWN_FINDING_LENGTH = 100;

// The path of the home folder of a person: on macOS and Linux, on Windows, and with hyphens in the place of the separators, as Claude Code names the folder of a project. A separator can be escaped as in JSON or encoded as in a web address, and there can be more than one. On macOS and Linux the backslash before the first slash is left out, because a search from each of many backslashes in a row takes quadratic time. A name begins with a letter, a digit, an underscore or U+FFFD, which stands for a letter whose bytes are not UTF-8, or with a letter outside ASCII that is encoded as in a web address. So a placeholder such as <name> or $USER is no finding. There is no list of exceptions: each one would be a way around the check. An address or a folder of the repository with the part home, followed by a name, is reported too (docs/wiki/Inside-the-Plugin.md, Paths of home folders).
const ENCODED_LETTER = String.raw`%[C-Fc-f][\dA-Fa-f]%[89ABab][\dA-Fa-f]`;
const HOME_FOLDER_NAME = String.raw`(?:[\p{L}\p{N}_\uFFFD]|${ENCODED_LETTER})(?:[\p{L}\p{N}._\uFFFD-]|${ENCODED_LETTER})*`;
const WINDOWS_SEPARATORS = String.raw`(?:[\\/]|%5c|%2f)+`;
// The form with hyphens begins a word, also after a character that is encoded or escaped: the-home-page is no path.
const HYPHENS_START = String.raw`(?<=^|[^\p{L}\p{N}-]|%[\dA-Fa-f]{2}|\\[nrt])`;
const HOME_FOLDER = new RegExp(
  [
    String.raw`(?:/|%2[Ff])(?:Users|home)(?:\\*/|%2[Ff])+${HOME_FOLDER_NAME}`,
    // The lookbehind leaves out a web address whose host is called users, also when the address is encoded or its slashes are escaped as in JSON. In %2Fc: and \nc: the letter before the c belongs to an encoded or escaped character, so the c is a drive and not the end of the scheme of an address.
    String.raw`(?i:[a-z](?::|%3a)${WINDOWS_SEPARATORS}(?<!(?<!%[\da-f]|\\)[a-z]{2}(?::|%3a)(?:\\?/|%2f){2})users${WINDOWS_SEPARATORS})${HOME_FOLDER_NAME}`,
    String.raw`${HYPHENS_START}-(?:Users|home)-${HOME_FOLDER_NAME}`,
    // C:\Users, and the same folder in the Windows Subsystem for Linux.
    String.raw`${HYPHENS_START}(?:[A-Za-z]-|-mnt-[a-z])-Users-${HOME_FOLDER_NAME}`,
  ].join("|"),
  "u",
);

// The paths of the repository.
const REPOSITORY_ROOT = path.resolve(import.meta.dirname, "..");
const PACKAGES_PATH = path.join(REPOSITORY_ROOT, "packages");
const PLUGIN_GO_PATH = path.join(PACKAGES_PATH, "plugin", "go");
const BINARIES_PATH = path.join(PLUGIN_GO_PATH, "solvers", "binaries.json");
const SCRIPTS_PATH = path.join(REPOSITORY_ROOT, "scripts");
const TESTS_PATH = path.join(REPOSITORY_ROOT, "tests");
const FIXTURES_PATH = path.join(TESTS_PATH, "fixtures");
const EXAMPLES_PATH = path.join(REPOSITORY_ROOT, "examples");
const WIKI_PATH = path.join(REPOSITORY_ROOT, "docs", "wiki");
// The tools of the release and of the title check stand in a folder of their own: npm obeys overrides only in the package.json it installs from, and Turborepo counts the lock file of the root for every task.
const RELEASE_TOOLS_PATH = path.join(SCRIPTS_PATH, "release");
const WORKFLOWS_PATH = path.join(REPOSITORY_ROOT, ".github", "workflows");
const GO_WORK_PATH = path.join(REPOSITORY_ROOT, "go.work");
// Turborepo: its tasks, and the file by which it tells the results of one kind of computer from those of another (scripts/test.mjs writes it).
const TURBOREPO_CONFIGURATION_PATH = path.join(REPOSITORY_ROOT, "turbo.json");
// The programs without which, as without golangci-lint, a test skips itself on a computer of a developer.
const SKIPPED_WITHOUT = ["jq", "python3"];
// The plugin and the tests need no C compiler. ttsc names a built plugin after the content of these programs, which two computers with the same system can have in different versions, and would then build a stored plugin again.
const NO_C_COMPILER = {
  AR: "none",
  CC: "none",
  CGO_ENABLED: "0",
  CXX: "none",
  FC: "none",
  GCCGO: "none",
  PKG_CONFIG: "none",
};
// Turborepo sends nothing to its maker.
const NO_TELEMETRY = { TURBO_TELEMETRY_DISABLED: "1" };
const CACHE_KEY_PATH = path.join(REPOSITORY_ROOT, "turbo-cache-key.json");
const GO_LINT_CONFIGURATION_PATH = path.join(REPOSITORY_ROOT, ".golangci.yml");
const OXLINT_CONFIGURATION_PATH = path.join(REPOSITORY_ROOT, ".oxlintrc.json");

// The paths of what is installed: the npm packages, and the programs in them.
const NODE_MODULES_PATH = path.join(REPOSITORY_ROOT, "node_modules");
const TTSC_PACKAGE_PATH = path.join(NODE_MODULES_PATH, "ttsc");
const TTSC_PATH = path.join(TTSC_PACKAGE_PATH, "lib", "launcher", "ttsc.js");
const TURBOREPO_PATH = path.join(NODE_MODULES_PATH, ".bin", "turbo");
const OXLINT_PATH = path.join(NODE_MODULES_PATH, ".bin", "oxlint");
// Where ttsc keeps the built plugin. The examples and the tests share it, so that it is built once, and it stands outside of node_modules, which every new installation deletes.
const PLUGIN_CACHE_PATH = path.join(REPOSITORY_ROOT, ".cache", "ttsc");
// Where the task build:brittleness puts the program that looks for brittle proofs.
const BRITTLENESS_PATH = path.join(REPOSITORY_ROOT, ".cache", "brittleness", "brittleness");

// What decides under which name and where ttsc keeps the built plugin. Every task gets it, also one without a trace, because turbo.json stores this folder.
const PLUGIN_ENVIRONMENT = { ...NO_C_COMPILER, TTSC_CACHE_DIR: PLUGIN_CACHE_PATH };
// What a traced task finds in its environment, whoever starts it. The home folder is one of this repository, where the caches of npm, Go and golangci-lint stay and nobody has settings. The time zone and the language are those that Bazel gives its tests.
const TASK_ENVIRONMENT = {
  ...PLUGIN_ENVIRONMENT,
  GIT_CONFIG_NOSYSTEM: "1",
  HOME: path.join(REPOSITORY_ROOT, ".cache", "home"),
  LC_CTYPE: "C.UTF-8",
  TZ: "UTC",
};
// What a traced task gets from the environment of its computer besides the variables that turbo.json names: where the programs and the temporary files are, and who signs for the server that the network goes through.
const KEPT_VARIABLES = ["NODE_EXTRA_CA_CERTS", "PATH", "TMPDIR"];
// How many seconds "npm test" waits for the first answer of the cache server.
const CACHE_SERVER_TIMEOUT = 20;

// How many issues one description can name, because GitHub is asked about all of them at once, and anyone can write a description.
const MOST_ISSUES = 20;

// Shared constants: no settings, but constants that more than one script or Node.js test needs.
const SUCCESS = 0;
// The status with which the command given to a script fails in a test.
const COMMAND_FAILED = 3;
// The position of the first argument in process.argv, after Node.js and the script.
const ARGUMENTS_START = 2;
const EMPTY_LENGTH = 0;
const MILLISECONDS_IN_SECOND = 1000;
const NOT_FOUND = -1;
// The line of a diagnostic that names no file.
const NO_LINE = 0;
// How the name of a fixture begins that asserts today's wrong behaviour, so it fails once the hole is fixed (docs/wiki/Inside-the-Plugin.md).
const KNOWN_HOLE_PREFIX = "known-hole-";
// The branch that every pull request goes to, as the last fetch left it. What a change affects is measured from where its branch left this one. The full name: Git would take a tag with the name origin/main first, and a pull request compared with its own commit would affect nothing.
const MAIN_BRANCH = "refs/remotes/origin/main";

export {
  BRITTLENESS_PATH,
  ARGUMENTS_START,
  BINARIES_PATH,
  BUNDLED_MODULE_VERSION,
  CACHE_KEY_PATH,
  CACHE_SERVER_TIMEOUT,
  KEPT_VARIABLES,
  NO_C_COMPILER,
  NO_TELEMETRY,
  SKIPPED_WITHOUT,
  COMMAND_FAILED,
  CONTAINER_CHECKOUT_PATH,
  CONTAINER_COMMAND,
  CONTAINER_DIGEST_LENGTH,
  CONTAINER_LABEL,
  CONTAINER_VOLUME_PATH,
  DIRECTORIES_ADDRESS,
  EMPTY_LENGTH,
  EXAMPLES_PATH,
  DOWNLOAD_RETRIES,
  DOWNLOAD_RETRY_WAIT,
  EXECUTABLE_MODE,
  FILES_ADDRESS,
  FILE_MODE,
  FIXTURES_PATH,
  GENERATED_PROGRAM_TIMEOUT,
  GIT_ATTRIBUTES_FILE,
  GOLANGCI_LINT_VERSION,
  GO_LINT_CONFIGURATION_PATH,
  GO_VERSION,
  GO_WORK_PATH,
  HOME_FOLDER,
  ISSUES_ADDRESS,
  KNOWN_HOLE_PREFIX,
  LOCK_FILES,
  MAIN_BRANCH,
  MILLISECONDS_IN_SECOND,
  MISE_LINUX_ARM64_SHA256,
  MISE_LINUX_X64_SHA256,
  MISE_RELEASES_ADDRESS,
  MISE_VERSION,
  MOST_ISSUES,
  NODE_MODULES_PATH,
  NODE_VERSION,
  NOT_FOUND,
  NPM_SETTINGS_FILE,
  NPM_VERSION,
  NO_LINE,
  OLDEST_NPM,
  OXLINT_CONFIGURATION_PATH,
  OXLINT_PATH,
  PACKAGES_PATH,
  PLUGIN_CACHE_PATH,
  PLUGIN_ENVIRONMENT,
  PLUGIN_GO_PATH,
  TASK_ENVIRONMENT,
  PROJECT_NAME,
  REGISTRY_ADDRESS,
  REGISTRY_TIMEOUT,
  RELEASE_TOOLS_PATH,
  REPOSITORY_ADDRESS,
  REPOSITORY_ROOT,
  SCRIPTS_PATH,
  SHOWN_DIAGNOSTIC_LINES,
  SHOWN_FINDING_LENGTH,
  SHOWN_LINES,
  SUCCESS,
  TESTS_PATH,
  TOLERATED_SEVERITIES,
  TOOLS_DIRECTORY,
  TTSC_MODULE,
  TTSC_PACKAGE_PATH,
  TTSC_PATH,
  TURBOREPO_CONFIGURATION_PATH,
  TURBOREPO_PATH,
  VULNERABLE_PACKAGE,
  WIKI_ADDRESS,
  WIKI_PATH,
  WORKFLOWS_PATH,
};
