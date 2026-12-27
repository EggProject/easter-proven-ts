import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export interface Bill {
  fee: number;
}

function feeOf(bill: Bill | null | undefined): number {
  if (bill == null) {
    return 0;
  }

  return bill.fee;
}

export function feeAfterRead(bill: Bill): PositiveOrZeroNumber {
  if (!Number.isFinite(bill.fee) || bill.fee < 0) {
    return 0;
  }

  feeOf(bill);

  return bill.fee;
}

export function feeWithDiscount(bill: Bill, discount: Bill | undefined): PositiveOrZeroNumber {
  if (!Number.isFinite(bill.fee) || bill.fee < 0) {
    return 0;
  }

  if (discount != undefined) {
    return bill.fee;
  }

  return 1;
}

export function feeWrong(bill: Bill): PositiveOrZeroNumber {
  return feeOf(bill) == null ? 1 : -1;
}
