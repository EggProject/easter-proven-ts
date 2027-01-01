class Tree {
  readonly children: readonly Tree[];
  constructor(children: readonly Tree[]) {
    this.children = children;
  }
}
function walk(tree: Tree): number[] {
  return [1, ...tree.children.flatMap((child: Tree): number[] => walk(child))];
}
export function probe(): number[] {
  return walk(new Tree([new Tree([]), new Tree([new Tree([])])]));
}
