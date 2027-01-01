// The star of yield* is no value, so visit(follower) is proven. Without the constant follower, the fact
// that node.follower is present is lost behind the yield: that part belongs to issue #71.
interface Node { readonly value: number; follower?: Node; }
function* visit(node: Node): Generator<number> {
  yield node.value;
  const follower = node.follower;
  if (follower !== undefined) {
    yield* visit(follower);
  }
}
export function read(): number {
  let sum = 0;
  for (const one of visit({ value: 1, follower: { value: 2 } })) { sum += one; }
  return sum;
}
export default { read };
