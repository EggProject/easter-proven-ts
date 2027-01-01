const Base = class { rank(): number { return 0; } };
function rankOf(item: InstanceType<typeof Base>): number { return item.rank(); }
export class Loud extends Base {
  other: InstanceType<typeof Base>;
  constructor(other: InstanceType<typeof Base>) { super(); this.other = other; }
  override rank(): number { return rankOf(this.other); }
}
