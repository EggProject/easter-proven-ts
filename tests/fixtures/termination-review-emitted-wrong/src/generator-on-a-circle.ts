interface Node { readonly value: number; next?: Node; }
function* visit(node: Node): Generator<number> {
  yield node.value;
  const next = node.next;
  if (next !== undefined) {
    yield* visit(next);
  }
}
export function read(): number {
  const odd: Node = { value: 1 };
  odd.next = odd;
  let sum = 0;
  for (const one of visit(odd)) { sum = one; }
  return sum;
}
