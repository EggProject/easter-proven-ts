export class Item { child: Item | undefined = build(); }
class Quiet extends Object { child: Item | undefined = undefined; }
let kind: new () => Item = Quiet;
export function choose(next: typeof Item): void { kind = next; }
function build(): Item { return new kind(); }
