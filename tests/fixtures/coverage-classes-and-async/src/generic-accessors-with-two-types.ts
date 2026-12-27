import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Setting<Value> {
  get value(): number;
  set value(next: Value);
}

export function loweredWrong(setting: Setting<PositiveOrZeroNumber>): void {
  setting.value = -1;
}

export function free(setting: Setting<number>): void {
  setting.value = -1;
}
