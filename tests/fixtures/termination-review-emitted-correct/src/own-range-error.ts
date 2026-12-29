import type { PositiveInteger } from "@easter-proven-ts/types";
class RangeError { public message: string; public constructor(message: string) { this.message = message; } }
void new RangeError("a");
export function pay(amount: PositiveInteger): PositiveInteger { return amount; }
export default { pay };
