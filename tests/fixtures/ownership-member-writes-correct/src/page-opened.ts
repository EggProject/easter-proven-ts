interface Counted {
  readonly count: number;
}
let shared: { count: number } = { count: 1 };
class Raising {
  readonly raised: number = (shared.count += 4);
}
namespace Shop {
  export class Opened {}
}
export const kinds = { Opened: Raising };
export function open(url: string): void {
  location.assign(url);
}
function change(counted: Counted): number {
  const before = counted.count;
  new Shop.Opened();
  return counted.count - before;
}
export function changed(): number {
  return change(shared);
}
