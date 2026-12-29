interface Tree {
  readonly children: readonly [Tree, Tree] | readonly [];
}
export function lengthOfTuples(tree: Tree): number {
  const waiting: Tree[] = [tree];
  let count = 0;
  for (let node = waiting.pop(); node !== undefined; node = waiting.pop()) {
    if (node.children.length === 0) {
      continue;
    }
    count += 1;
    waiting.push(...node.children);
  }
  return count;
}
export const probe = (): unknown =>
  lengthOfTuples({ children: [{ children: [] }, { children: [] }] });
