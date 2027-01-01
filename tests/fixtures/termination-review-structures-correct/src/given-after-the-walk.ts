// What other code gets cannot change the tree in front of the walk.
interface Tree { value: number; children: Tree[] }
interface Seen { readonly value: number; readonly children: readonly Seen[] }
function walk(tree: Tree): number {
  return tree.children.reduce((sum: number, child: Tree): number => sum + walk(child), 1);
}
export function behind(tree: Tree, give: (given: Tree) => void): number {
  const count = walk(tree);
  give(tree);
  return count;
}
export function ofPart(tree: Tree, give: (value: number) => void): number { give(tree.value); return walk(tree); }
export function ofOther(tree: Tree, give: (names: readonly string[]) => void): number { give(["a"]); return walk(tree); }
export function visit(tree: Tree, look: (value: number) => void): void {
  look(tree.value);
  tree.children.forEach((child: Tree): void => { visit(child, look); });
}
export function read(tree: Seen, look: (node: Seen) => void): void {
  look(tree);
  tree.children.forEach((child: Seen): void => { read(child, look); });
}
