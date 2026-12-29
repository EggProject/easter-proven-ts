const key = "rank";
class Base { rank(): number { return 0; } }
function rankOf(item: Base): number { return item.rank(); }
export class Loud extends Base {
  other: Base;
  constructor(other: Base) { super(); this.other = other; }
  override [key](): number { return rankOf(this.other); }
}
