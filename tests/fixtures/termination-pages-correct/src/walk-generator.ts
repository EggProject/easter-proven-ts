export function* nodes(node: Node): Generator<Node> {
  yield node;
  for (const child of node.childNodes) {
    yield* nodes(child);
  }
}
export function count(node: Node): number {
  let sum = 0;
  for (const each of nodes(node)) {
    if (each instanceof Element) {
      sum += 1;
    }
  }
  return sum;
}
