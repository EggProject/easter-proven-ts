// Object.assign gives a tree itself as its part.
interface Tree { value: number; children: Tree[] }
export function walk(node: Tree): number {
  return node.children.reduce((sum: number, child: Tree): number => sum + walk(child), 1);
}
export function start(): number {
  const tree: Tree = { value: 1, children: [] };
  Object.assign(tree, { children: [tree] });
  return walk(tree);
}
