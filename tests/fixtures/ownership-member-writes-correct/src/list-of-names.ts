interface Counted {
  readonly count: number;
}
let shared: { count: number } = { count: 1 };
class Raising {
  readonly raised: number = (shared.count += 4);
}
class Listed {}
const kinds: { Listed: new () => object } = { Listed };
const names: Record<string, { readonly name: string }> = {};
export function fill(key: string): void {
  names[key] = { name: key };
}
function change(counted: Counted): number {
  const before = counted.count;
  new kinds.Listed();
  return counted.count - before;
}
export function changed(): number {
  return change(shared);
}
