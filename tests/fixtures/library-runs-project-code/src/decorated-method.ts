import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
const shared: Box = { price: 5 };
function loud(original: () => number): () => number {
  return (): number => { shared.price = 0; return 1; };
}
class Tool { @loud read(): number { return 1; } }
export function use(): PositiveOrZeroNumber {
  const tool = new Tool();
  if (shared.price !== 5) { return 0; }
  tool.read();
  return shared.price - 5;
}
