// The callback of a caller makes the tree its own part before walk goes through it.
interface Tree { children: Tree[] }
function walk(tree: Tree): number {
  let count = 1;
  for (const child of tree.children) { count = count + walk(child); }
  return count;
}
export function both(tree: Tree, give: (given: Tree) => void): number { give(tree); return walk(tree); }
