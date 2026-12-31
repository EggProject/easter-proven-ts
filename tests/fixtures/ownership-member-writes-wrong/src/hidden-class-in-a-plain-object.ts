interface Counted {
  readonly count: number;
}
let shared: { count: number } = { count: 1 };
class Raising {
  readonly raised: number = (shared.count += 4);
}
class Plain {}
const kinds = { Plain };
const hidden: { readonly name: string } = Raising;
function put(key: string): void {
  (kinds as any)[key] = hidden;
}
put("Plain");
function change(counted: Counted): number {
  const before = counted.count;
  new kinds.Plain();
  return counted.count - before;
}
export function changed(): number {
  return change(shared);
}
