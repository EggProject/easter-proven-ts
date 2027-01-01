// The helper runs only the function that walks: no other code gets the tree.
interface Tree {
  value: number;
  children: Tree[];
}
function each(nodes: Tree[], run: (node: Tree) => void): void {
  for (const node of nodes) {
    run(node);
  }
}
export function values(roots: Tree[]): number[] {
  const found: number[] = [];
  each(roots, function visit(node: Tree): void {
    found.push(node.value);
    each(node.children, visit);
  });
  return found;
}
