import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Reader {
  read(): PositiveOrZeroNumber;
}
export function reader(): Reader {
  return {
    read(): PositiveOrZeroNumber {
      return 1;
    },
  };
}
export function readerWrong(): Reader {
  return {
    read(): PositiveOrZeroNumber {
      return -1;
    },
  };
}
