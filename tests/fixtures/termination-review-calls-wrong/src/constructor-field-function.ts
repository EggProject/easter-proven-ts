let kept: Item | undefined;
export function keep(item: Item): void { kept = item; }
export class Item {
  public action: () => number;
  public constructor() { this.action = again; }
}
function again(): number { return kept === undefined ? 0 : runOf(kept); }
function runOf(item: Item): number { return item.action(); }
