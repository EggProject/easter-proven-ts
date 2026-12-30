const list: number[] = [1];
interface Box { count: number }
const own: Box = { count: 1 };
Object.defineProperty(own, "count", { get: (): number => { list.push(1); return 2; } });
(globalThis as unknown as { mine: unknown }).mine = own; declare const mine: Box;
export function f(): number { let sum: number = 0; for (const x of list) { sum = mine.count; } return sum; }
