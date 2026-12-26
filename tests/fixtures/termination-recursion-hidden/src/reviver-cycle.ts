import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Tree { children: Tree[]; }
function walk(tree: Tree): PositiveOrZeroNumber { tree.children.map((child: Tree): PositiveOrZeroNumber => walk(child)); return 1; }
export function f(): PositiveOrZeroNumber {
  const tree: Tree = JSON.parse('{"children":[]}', function (this: Tree, key: string, value: Tree[]): Tree[] { if (key === "children") { value.push(this); } return value; });
  return walk(tree);
}
