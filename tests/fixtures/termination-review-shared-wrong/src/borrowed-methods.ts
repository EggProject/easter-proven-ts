import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

// The program declares members with the names call, apply and bind. The recursions below still run
// the methods of every function: their first argument is the value of this, so left never falls.
export class Row {
  public call(): number {
    return 1;
  }

  public apply(): number {
    return 1;
  }

  public bind(): number {
    return 1;
  }
}

export function byCall(this: unknown, left: PositiveOrZeroInteger, other: number): number {
  return left === 0 ? 0 : 1 + byCall.call(left - 1, left, other - 1);
}

export function byOptionalCall(this: unknown, left: PositiveOrZeroInteger, other: number): number {
  return left === 0 ? 0 : 1 + byOptionalCall?.call(left - 1, left, other - 1);
}

export function byApply(this: unknown, left: PositiveOrZeroInteger, other: number): number {
  return left === 0 ? 0 : 1 + byApply.apply(left - 1, [left, other - 1]);
}

export function byBind(this: unknown, left: PositiveOrZeroInteger, other: number): number {
  return left === 0 ? 0 : 1 + byBind.bind(left - 1, left, other - 1)();
}
