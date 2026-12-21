import type { NonNegative } from "@easter-proven-ts/types";

export class Account {
  accessor balance: NonNegative = 0;
}

export class AccountWrong {
  accessor balance: NonNegative = -1;
}
