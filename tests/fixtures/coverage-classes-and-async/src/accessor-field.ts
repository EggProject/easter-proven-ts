import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Account {
  accessor balance: PositiveOrZeroNumber = 0;
}

export class AccountWrong {
  accessor balance: PositiveOrZeroNumber = -1;
}
