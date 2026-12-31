interface Counted {
  readonly count: number;
}
let shared: { count: number } = { count: 1 };
class Raising {
  readonly raised: number = (shared.count += 4);
}
class HighRaising extends Raising {}
namespace Shop {
  export class High {}
}
const kinds: { High?: new () => object } = {};
kinds.High = HighRaising;
function change(counted: Counted): number {
  const before = counted.count;
  new Shop.High();
  return counted.count - before;
}
export function changed(): number {
  return change(shared);
}
