import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
}
declare function save(item: Item): void;
declare function report(given: unknown): void;
export function saved(price: PositiveOrZeroNumber): boolean {
  const item: Item = { price };
  try {
    save(item);
  } catch (error) {
    report(error);
    return false;
  }
  return true;
}
export function parsed(text: string): string {
  try {
    const body: unknown = JSON.parse(text);
    report(body);
    return "";
  } catch (error) {
    return error instanceof Error ? error.message : String(error);
  }
}
