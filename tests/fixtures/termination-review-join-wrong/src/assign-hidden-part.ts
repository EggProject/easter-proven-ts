// The type of the source does not name the part that it has.
interface Tree { value: number; children: Tree[] }
export function walk(node: Tree): number {
  return node.children.reduce((sum: number, child: Tree): number => sum + walk(child), 1);
}
export function start(): number {
  const tree: Tree = { value: 1, children: [] };
  const wide: Tree = { value: 2, children: [tree] };
  const narrow: { readonly value: number } = wide;
  Object.assign(tree, narrow);
  return walk(tree);
}
