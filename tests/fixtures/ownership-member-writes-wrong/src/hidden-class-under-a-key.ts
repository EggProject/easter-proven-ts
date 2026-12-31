interface Counted {
  readonly count: number;
}
let shared: { count: number } = { count: 1 };
class Raising {
  readonly raised: number = (shared.count += 4);
}
class Keyed {}
const kinds: { Keyed: new () => object } = { Keyed };
const hidden: { readonly name: string } = Raising;
function put(key: string): void {
  (kinds as any)[key] = hidden;
}
put("Keyed");
function change(counted: Counted): number {
  const before = counted.count;
  new kinds.Keyed();
  return counted.count - before;
}
export function changed(): number {
  return change(shared);
}
