import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Event { at: Date; name: string }
const events: Event[] = [];
function log(name: string, at: Date): void { events.push({ at, name }); }
export function run(): number { const now = new Date(); log("a", now); return now.getTime(); }
