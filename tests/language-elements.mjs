// The whole of TypeScript, as the installed compiler describes it: every kind of node and token, and every property of a node that can hold an expression, a type or a statement. Both come from what the package `typescript` publishes, so a new version with a new element is noticed.
import { EMPTY_LENGTH, REPOSITORY_ROOT } from "#scripts/settings.mjs";
import {
  SyntaxKind,
  getChildren,
  isInterfaceDeclaration,
  isPropertySignatureDeclaration,
  isTypeAliasDeclaration,
} from "typescript/ast";
import { API } from "typescript/sync";
import path from "node:path";
import { readFile } from "node:fs/promises";

/**
 * A node of a syntax tree.
 * @typedef {import("typescript/ast").Node} Node
 */

// The declarations that TypeScript generates from the same list as its compiler. The class of every node stands there as an interface.
const DECLARATIONS = "node_modules/typescript/dist/ast/ast.generated.d.ts";
const KIND = /^SyntaxKind\.(?<kind>\w+)$/u;
const NAME = /\b[A-Z]\w+/gu;
// What stands in the declarations beside the parts of a node.
const NO_PARTS = new Set(["kind", "parent"]);

/**
 * Parses modules with the installed compiler.
 * @param {ReadonlyMap<string, string>} modules - The names of their files, which need not exist, by their texts.
 * @returns {readonly import("typescript/ast").SourceFile[]} The trees.
 */
const parse = (modules) => {
  using compiler = new API();
  return modules
    .entries()
    .map(([text, name]) => {
      const file = path.join(REPOSITORY_ROOT, name);
      return compiler.createSourceFile(file, text).sourceFile;
    })
    .toArray();
};

const declarations = await readFile(path.join(REPOSITORY_ROOT, DECLARATIONS), "utf8");
const parsed = parse(new Map([[declarations, DECLARATIONS]]));
const statements = parsed.flatMap(({ statements: found }) => found.filter(Boolean));
const interfaces = new Map(
  statements.filter((node) => isInterfaceDeclaration(node)).map((node) => [node.name.text, node]),
);
const aliases = new Map(
  statements.filter((node) => isTypeAliasDeclaration(node)).map((node) => [node.name.text, node]),
);

/**
 * The text of a node of the declarations.
 * @param {Readonly<Pick<Node, "end" | "pos">>} node - The node.
 * @returns {string} The text.
 */
const textOf = ({ end, pos }) => declarations.slice(pos, end).trim();

/**
 * The interfaces that one extends.
 * @param {string} name - Its name.
 * @returns {readonly string[]} The names.
 */
const basesOf = (name) => {
  const clauses = interfaces.get(name)?.heritageClauses ?? [];
  return clauses
    .flatMap(({ types }) => types.flatMap((type) => textOf(type).match(NAME) ?? []))
    .filter((base) => interfaces.has(base));
};

/**
 * Whether an interface is another one or extends it.
 * @param {string} name - Its name.
 * @param {string} wanted - The name of the other one.
 * @returns {boolean} True when it is.
 */
const isA = (name, wanted) => name === wanted || basesOf(name).some((base) => isA(base, wanted));

/**
 * The properties of an interface and of those that it extends.
 * @param {string} name - Its name.
 * @returns {ReadonlyMap<string, string>} The texts of their types.
 */
const propertiesOf = (name) => {
  const properties = new Map(
    basesOf(name).flatMap((base) => propertiesOf(base).entries().toArray()),
  );
  const members = interfaces.get(name)?.members ?? [];
  for (const member of members) {
    if (isPropertySignatureDeclaration(member) && member.type) {
      properties.set(textOf(member.name), textOf(member.type));
    }
  }
  return properties;
};

/**
 * The interfaces that a type names, also through its aliases.
 * @param {string} type - The text of the type.
 * @param {ReadonlySet<string>} followed - The aliases on the way, some of which name themselves.
 * @returns {readonly string[]} The names.
 */
const namedIn = (type, followed = new Set()) => {
  return (type.match(NAME) ?? []).flatMap((name) => {
    const alias = aliases.get(name);
    if (alias) {
      return followed.has(name) ? [] : namedIn(textOf(alias.type), followed.union(new Set([name])));
    }
    return interfaces.has(name) ? [name] : [];
  });
};

/**
 * A place of a node: the kind of the node and the property that holds other nodes.
 * @typedef {{ readonly kind: string, readonly property: string }} Slot
 */

/**
 * Every place where an expression, a type or a statement can stand.
 * @returns {readonly Slot[]} The places.
 */
const findSlots = () => {
  const names = interfaces.keys().toArray();
  return names.flatMap((name) => {
    const properties = propertiesOf(name);
    const kind = KIND.exec(properties.get("kind") ?? "")?.groups?.kind ?? "";
    if (kind === "") {
      return [];
    }
    return properties
      .entries()
      .filter(([property, type]) => {
        return (
          !NO_PARTS.has(property) &&
          namedIn(type).some((part) =>
            ["ExpressionBase", "StatementBase", "TypeNodeBase"].some((base) => isA(part, base)),
          )
        );
      })
      .map(([property]) => ({ kind, property }))
      .toArray();
  });
};

const kindNames = /** @type {Map<number, string>} */ (new Map());
for (const [name, kind] of Object.entries(SyntaxKind)) {
  // A number with several names, such as the first one of a range, has its own name first.
  if (typeof kind === "number" && !kindNames.has(kind)) {
    kindNames.set(kind, name);
  }
}

const slots = Map.groupBy(findSlots(), ({ kind }) => kind);

/**
 * Every element of TypeScript: a kind of node or token as `Kind`, a place in a node as `Kind.property`.
 * @type {ReadonlySet<string>}
 */
const elements = new Set(
  Iterator.concat(
    kindNames.values(),
    findSlots().map(({ kind, property }) => `${kind}.${property}`),
  ),
);

/**
 * The elements in a tree.
 * @param {Node} node - Its root.
 * @param {import("typescript/ast").SourceFile} file - The file.
 * @returns {readonly string[]} The elements.
 */
// oxlint-disable-next-line typescript/prefer-readonly-parameter-types -- the nodes are those of TypeScript, whose lists of nodes can be written
const elementsBelow = (node, file) => {
  const kind = kindNames.get(node.kind) ?? "";
  const filled = (slots.get(kind) ?? []).filter(({ property }) => {
    const part = /** @type {unknown} */ (Reflect.get(node, property));
    // An empty list is no part.
    return Array.isArray(part) ? part.length > EMPTY_LENGTH : Boolean(part);
  });
  return [
    kind,
    ...filled.map(({ property }) => `${kind}.${property}`),
    ...getChildren(node, file).flatMap((child) => elementsBelow(child, file)),
  ];
};

/**
 * The elements in modules.
 * @param {ReadonlyMap<string, string>} modules - The names of their files by their texts.
 * @returns {ReadonlySet<string>} The elements.
 */
const elementsIn = (modules) =>
  new Set(parse(modules).flatMap((file) => elementsBelow(file, file)));

export { elements, elementsIn };
