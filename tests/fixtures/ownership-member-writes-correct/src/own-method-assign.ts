interface Counted {
  readonly count: number;
}
let shared: { count: number } = { count: 1 };
class Raising {
  readonly raised: number = (shared.count += 4);
}
namespace Shop {
  export class Assigned {}
}
export const kinds = { Assigned: Raising };
class Desk {
  assigned: string = "";
  assign(name: string): void {
    this.assigned = name;
  }
}
new Desk().assign("first");
function change(counted: Counted): number {
  const before = counted.count;
  new Shop.Assigned();
  return counted.count - before;
}
export function changed(): number {
  return change(shared);
}
