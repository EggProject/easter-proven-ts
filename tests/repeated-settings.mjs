// What tests/settings.test.mjs compares: the files of the repository, the settings of the plugin, and the list copies with every text that a file has to repeat because it cannot read the central file of the setting.
import path from "node:path";
import { pluginTexts } from "#scripts/settings-checks.mjs";
import { readFile } from "node:fs/promises";
import { repositoryFiles } from "#scripts/repository-files.mjs";

const settings = await import("#scripts/settings.mjs");
const { NODE_VERSION, PROJECT_NAME, REPOSITORY_ROOT } = settings;
const MISE_CONFIGURATION = "mise.toml";
const SETUP_ACTION = ".github/actions/setup/action.yml";
const ENTRYPOINT = "scripts/container-entrypoint.sh";
const RELEASE_WORKFLOW = ".github/workflows/release.yml";
const TITLE_WORKFLOW = ".github/workflows/title.yml";
const WIKI_WORKFLOW = ".github/workflows/wiki.yml";

const REPEATING_FILE =
  /\.(?:[cm]?js|go|html|json|md|mod|sh|toml|tsx?|yml)$|^(?:\.gitignore|Dockerfile)$/u;

/**
 * Reads the files of the repository that can repeat a setting: code, documents and configurations, by their extension, the Dockerfile and .gitignore.
 * @returns {Promise<Record<string, string>>} The texts, by path.
 */
const readFiles = async () => {
  const files = await repositoryFiles();
  const names = files.filter((file) => REPEATING_FILE.test(file));
  const texts = await Promise.all(
    names.map(async (file) => [file, await readFile(path.join(REPOSITORY_ROOT, file), "utf8")]),
  );
  return /** @type {Record<string, string>} */ (Object.fromEntries(texts));
};

const files = await readFiles();

/**
 * The files whose path matches a pattern.
 * @param {string} pattern - The source of the regular expression.
 * @returns {Record<string, string>} The files that match.
 */
const matching = (pattern) => {
  const expression = new RegExp(pattern, "u");
  return Object.fromEntries(Object.entries(files).filter(([file]) => expression.test(file)));
};

const names = pluginTexts(files);

/**
 * A number among the settings of the plugin, as the documents write it.
 * @param {string} name - The name of the setting.
 * @returns {string} The number with a comma between the thousands.
 */
const pluginNumber = (name) => {
  const declaration = new RegExp(String.raw`^\t${name} += (?<number>[\d_]+)$`, "mu");
  const text = files["packages/plugin/go/settings/settings.go"];
  const number = declaration.exec(text)?.groups?.number ?? "";
  return Number(number.replaceAll("_", "")).toLocaleString("en-US");
};

/**
 * A path of the scripts as a file of the repository names it.
 * @param {string} absolute - The absolute path.
 * @returns {string} The path from the root of the repository.
 */
const inRepository = (absolute) => path.relative(REPOSITORY_ROOT, absolute);

const { LibraryPackage: libraryPackage, NpmScope: scope, PluginPackage: pluginPackage } = names;
const fixtures = inRepository(settings.FIXTURES_PATH);
const plugin = inRepository(settings.PLUGIN_GO_PATH);
const releaseTools = inRepository(settings.RELEASE_TOOLS_PATH);
const wiki = inRepository(settings.WIKI_PATH);
const { REPOSITORY_ADDRESS: address } = settings;
const { host, pathname } = new URL(address);
const repository = pathname.replace("/", "");
const exampleConfigurations = Object.keys(matching(String.raw`^examples/[^/]+/tsconfig\.json$`));
const pluginEntry = `"transform": "${pluginPackage}"`;
// What a file has to repeat because it cannot read the central file.
const copies = [
  { file: "packages/plugin/plugin.cjs", text: `name: "${pluginPackage}",` },
  { file: "packages/plugin/package.json", text: `"name": "${pluginPackage}",` },
  { file: "packages/types/package.json", text: `"name": "${libraryPackage}",` },
  { file: "package.json", text: `"name": "${PROJECT_NAME}",` },
  { file: "README.md", text: `"${pluginPackage}": "file:` },
  { file: "README.md", text: `from "${libraryPackage}"` },
  { file: "examples/nextjs/app/layout.tsx", text: `title: "${PROJECT_NAME} Next.js cart"` },
  { file: MISE_CONFIGURATION, text: `node = "${NODE_VERSION}"\n` },
  { file: MISE_CONFIGURATION, text: `golangci-lint" = "${settings.GOLANGCI_LINT_VERSION}"\n` },
  { file: SETUP_ACTION, text: `/${settings.TOOLS_DIRECTORY}/bin"` },
  { file: "Dockerfile", text: `WORKDIR ${settings.CONTAINER_VOLUME_PATH}\n` },
  { file: "Dockerfile", text: `HOME=${settings.CONTAINER_VOLUME_PATH}/.cache/home \\\n` },
  {
    file: "Dockerfile",
    text: `TTSC_CACHE_DIR=${settings.CONTAINER_VOLUME_PATH}/${inRepository(settings.PLUGIN_CACHE_PATH)}\n`,
  },
  { file: "Dockerfile", text: `ENTRYPOINT ["${settings.CONTAINER_CHECKOUT_PATH}/scripts/` },
  {
    file: ENTRYPOINT,
    text: ` ${settings.CONTAINER_CHECKOUT_PATH}/ ${settings.CONTAINER_VOLUME_PATH}/`,
  },
  {
    file: ENTRYPOINT,
    text: `PATH="${settings.CONTAINER_VOLUME_PATH}/${settings.TOOLS_DIRECTORY}/bin:$PATH"`,
  },
  { file: ENTRYPOINT, text: `rm -rf ${inRepository(settings.PLUGIN_CACHE_PATH)}/plugins/` },
  { file: "package.json", text: `"packageManager": "npm@${settings.NPM_VERSION}"` },
  { file: ".gitignore", text: `${settings.TOOLS_DIRECTORY}/\n` },
  { file: "package.json", text: `"node": ">=${NODE_VERSION}"` },
  { file: "packages/plugin/package.json", text: `"node": ">=${NODE_VERSION}"` },
  { file: WIKI_WORKFLOW, text: `paths: ["${wiki}/**", ` },
  { file: WIKI_WORKFLOW, text: `sparse-checkout: ${wiki}\n` },
  { file: WIKI_WORKFLOW, text: `cp -R ${wiki}/. ` },
  { file: ".github/workflows/codeql.yml", text: `working-directory: ${plugin}\n` },
  { file: ".oxfmtrc.json", text: `"${fixtures}/*/src/**"` },
  { file: ".oxlintrc.json", text: `"${fixtures}/**"` },
  { file: "package.json", text: `"${fixtures}/` },
  {
    file: "docs/wiki/How-the-Proof-Works.md",
    text: ` solver steps, ${pluginNumber("DirectProofLimit")}, `,
  },
  {
    file: "docs/wiki/How-the-Proof-Works.md",
    text: ` up to ${pluginNumber("MaximumUnrolledIterations")} iterations `,
  },
  { file: "docs/wiki/Speed.md", text: ` limit of ${pluginNumber("DirectProofLimit")} steps` },
  { file: "docs/wiki/Speed.md", text: ` cannot decide to ${pluginNumber("SpacerLimit")}.` },
  // The names stand in front, because two limits can have the same number. The formatter fills the column up to the longest name.
  ...[
    "DirectProofLimit",
    "InvariantLimit",
    "SpacerLimit",
    "StrongerInvariantLimit",
    "UnrolledLimit",
    "WithoutSumsLimit",
  ].map((name) => {
    const column = `\`${name}\``.padEnd("`StrongerInvariantLimit`".length);
    return {
      file: "docs/wiki/Inside-the-Solver.md",
      text: `| ${column} | ${pluginNumber(name).padEnd(pluginNumber("DirectProofLimit").length)} |`,
    };
  }),
  {
    file: "docs/wiki/Inside-the-Prover.md",
    text: ` up to ${pluginNumber("MaximumUnrolledIterations")} iterations `,
  },
  { file: "docs/wiki/Inside-the-Solver.md", text: `\`${names.StringTactic}\`` },
  { file: "README.md", text: `  ${names.GeneratedNamePrefix}` },
  { file: "README.md", text: `: ${names.ViolationPrefix}contract ` },
  { file: ".github/dependabot.yml", text: `"${scope}/*"` },
  { file: "examples/react-vite/index.html", text: `<title>${PROJECT_NAME} ` },
  { file: "examples/vanilla-vite/index.html", text: `<title>${PROJECT_NAME} ` },
  ...exampleConfigurations.map((file) => ({ file, text: pluginEntry })),
  { file: ".golangci.yml", text: `- ${host}${pathname}/${plugin}\n` },
  { file: ".golangci.yml", text: `- ${settings.TTSC_MODULE}/driver\n` },
  { file: `${plugin}/go.mod`, text: `module ${host}${pathname}/${plugin}\n` },
  {
    file: `${plugin}/go.mod`,
    text: `\t${settings.TTSC_MODULE} ${settings.BUNDLED_MODULE_VERSION}\n`,
  },
  { file: RELEASE_WORKFLOW, text: `npm ci --ignore-scripts --prefix ${releaseTools}\n` },
  { file: RELEASE_WORKFLOW, text: `run: ${releaseTools}/node_modules/` },
  { file: TITLE_WORKFLOW, text: `npm ci --ignore-scripts --prefix ${releaseTools}\n` },
  { file: TITLE_WORKFLOW, text: ` ${releaseTools}/node_modules/` },
  { file: TITLE_WORKFLOW, text: ` ${releaseTools}/title-rules.json ` },
  { file: ".github/dependabot.yml", text: `- /${releaseTools}\n` },
  { file: RELEASE_WORKFLOW, text: `github.repository == '${repository}'` },
  { file: WIKI_WORKFLOW, text: `github.repository == '${repository}'` },
  { file: ".github/ISSUE_TEMPLATE/1-bug.yml", text: `](${settings.FILES_ADDRESS}CONTRIBUTING.md)` },
  {
    file: ".github/ISSUE_TEMPLATE/1-bug.yml",
    text: `](${settings.FILES_ADDRESS}docs/coverage.md)`,
  },
  {
    file: ".github/ISSUE_TEMPLATE/2-proposal.yml",
    text: `](${settings.FILES_ADDRESS}CONTRIBUTING.md)`,
  },
  { file: ".github/ISSUE_TEMPLATE/config.yml", text: `url: ${address}/security/advisories/new\n` },
  { file: "AGENTS.md", text: `](${address}/wiki)` },
  { file: "AGENTS.md", text: ` --repo ${repository} ` },
  { file: "CONTRIBUTING.md", text: `](${address}/issues/new/choose)` },
  { file: "README.md", text: `](${address}/releases)` },
  { file: "README.md", text: `](${address}/wiki)` },
  { file: "SECURITY.md", text: `](${address}/issues/new/choose)` },
  { file: "SECURITY.md", text: `](${address}/security/advisories/new)` },
];

export { copies, files, inRepository, matching, names };
