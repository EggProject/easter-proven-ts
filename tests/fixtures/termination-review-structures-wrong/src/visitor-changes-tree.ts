// The visitor of the caller can make a node its own part while the walk runs.
interface Tree { children: Tree[] }
export function visit(tree: Tree, look: (node: Tree) => void): void {
  look(tree);
  for (const child of tree.children) { visit(child, look); }
}
