// The emitted code counts the ways to every part. A chain has one way to each, however long it is.
interface Tree {
  readonly value: number;
  readonly children: readonly Tree[];
}
interface Pair {
  readonly first: Pair | null;
  readonly second: Pair | null;
}
export function size(tree: Tree): number {
  const open: Tree[] = [tree];
  let count = 0;
  while (open.length > 0) {
    const node = open.pop();
    if (node === undefined) {
      return count;
    }
    count += 1;
    open.push(...node.children);
  }
  return count;
}
export function pairs(pair: Pair): number {
  const open: Pair[] = [pair];
  let count = 0;
  while (open.length > 0) {
    const node = open.pop();
    if (node === undefined) {
      return count;
    }
    count += 1;
    if (node.first !== null) {
      open.push(node.first);
    }
    if (node.second !== null) {
      open.push(node.second);
    }
  }
  return count;
}
export function twice(tree: Tree): number {
  const open: Tree[] = [tree];
  let count = 0;
  while (open.length > 0) {
    const node = open.pop();
    if (node === undefined) {
      return count;
    }
    count += 1;
    open.push(...node.children);
    open.push(...node.children);
  }
  return count;
}
