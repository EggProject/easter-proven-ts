interface Tree {
  readonly children: readonly Tree[];
}

export function partsOf(tree: Tree): readonly Tree[] {
  const found: Tree[] = [];
  for (const child of tree.children) {
    found.push(child);
    found.push(...partsOf(child));
  }
  return found;
}
