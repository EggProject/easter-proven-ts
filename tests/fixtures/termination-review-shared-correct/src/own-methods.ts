import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

// Methods of the program with the names call, apply and bind get their arguments as every other
// method does.
export class Row {
  public call(left: PositiveOrZeroInteger): number {
    return left === 0 ? 0 : 1 + this.call(left - 1);
  }

  public apply(left: PositiveOrZeroInteger): number {
    return left === 0 ? 0 : 1 + this.apply(left - 1);
  }

  public bind(left: PositiveOrZeroInteger): number {
    return left === 0 ? 0 : 1 + this["bind"](left - 1);
  }
}

export function plain(left: PositiveOrZeroInteger): number {
  return left === 0 ? 0 : 1 + plain(left - 1);
}

export const counted = (): number => {
  const row = new Row();
  return row.call(1) + row.apply(2) + row.bind(3) + plain(4);
};
