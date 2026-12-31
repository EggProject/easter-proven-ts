interface Counted {
  readonly count: number;
}
let shared: { count: number } = { count: 1 };
class Raising {
  readonly raised: number = (shared.count += 4);
}
class DefinedPlain {}
const kinds = { DefinedPlain };
const hidden: { readonly name: string } = Raising;
function put(key: string): void {
  Object.defineProperty(kinds, key, { value: hidden });
}
put("DefinedPlain");
function change(counted: Counted): number {
  const before = counted.count;
  new kinds.DefinedPlain();
  return counted.count - before;
}
export function changed(): number {
  return change(shared);
}
