import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
class Trap { price: number = 1; valueOf(): number { this.price = -1; return 1; } }
export function use(trap: Trap, value: number | Trap): PositiveOrZeroNumber { if (!Number.isFinite(trap.price) || trap.price < 0) { return 0; } if (trap as unknown == value) { return trap.price; } return trap.price; }
