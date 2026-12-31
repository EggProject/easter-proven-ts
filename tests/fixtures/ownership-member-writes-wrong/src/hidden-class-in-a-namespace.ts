interface Counted {
  readonly count: number;
}
let shared: { count: number } = { count: 1 };
class Raising {
  readonly raised: number = (shared.count += 4);
}
namespace Kinds {
  export class Exported {}
}
const hidden: { readonly name: string } = Raising;
function put(key: string): void {
  (Kinds as any)[key] = hidden;
}
put("Exported");
function change(counted: Counted): number {
  const before = counted.count;
  new Kinds.Exported();
  return counted.count - before;
}
export function changed(): number {
  return change(shared);
}
