// Recursions over the parts of a value. Each one ends because the value has no cycle: a caller in the program proves it, and the emitted code checks it for every other caller.

export interface Tree {
  readonly name: string;
  readonly children: readonly Tree[];
}

export function countNodes(tree: Tree): number {
  let total = 1;
  for (const child of tree.children) {
    total = total + countNodes(child);
  }
  return total;
}

// The function itself is the callback.
export function countByName(tree: Tree): number {
  return tree.children.map(countByName).length;
}

export function countByArrow(tree: Tree): number {
  return tree.children.reduce((total: number, child: Tree): number => total + countByArrow(child), 1);
}

// The list of the names is given on, and gets longer: it is another list than the one that is read.
function collectInto(tree: Tree, names: string[]): void {
  names.push(tree.name);
  for (const child of tree.children) {
    collectInto(child, names);
  }
}

export function namesOf(tree: Tree): readonly string[] {
  const names: string[] = [];
  collectInto(tree, names);
  return names;
}

// Two functions that call each other.
function countAll(trees: readonly Tree[]): number {
  let total = 0;
  for (const tree of trees) {
    total = total + countWithAll(tree);
  }
  return total;
}

export function countWithAll(tree: Tree): number {
  return 1 + countAll(tree.children);
}

// A part that can be missing.
export interface Menu {
  readonly label: string;
  readonly items?: readonly Menu[];
}

export function labelsOf(menu: Menu): readonly string[] {
  return [menu.label, ...(menu.items ?? []).flatMap(labelsOf)];
}

// Every branch gives other parts on.
export type Expression =
  | { readonly kind: "number"; readonly value: number }
  | { readonly kind: "sum"; readonly left: Expression; readonly right: Expression };

export function evaluate(expression: Expression): number {
  return expression.kind === "number"
    ? expression.value
    : evaluate(expression.left) + evaluate(expression.right);
}

// No caller can have a list that the call makes itself.
export function partsOf(tree: Tree): readonly Tree[] {
  const found: Tree[] = [];
  for (const child of tree.children) {
    found.push(child);
    found.push(...partsOf(child));
  }
  return found;
}
