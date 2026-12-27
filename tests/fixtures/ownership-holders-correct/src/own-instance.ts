import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export class Marked {
  private readonly mark: number = 1;
  price: number = 5;
  marked(): number {
    return this.mark;
  }
}
const kept: unknown[] = [];
function keepText(value: Marked | string): void {
  if (value instanceof Marked) {
    return;
  }
  kept.push(value);
}
export function made(): Marked {
  const item = new Marked();
  keepText(item);
  return item;
}
