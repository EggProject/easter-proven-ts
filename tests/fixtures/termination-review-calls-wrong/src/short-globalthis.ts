export function replace(): void { const box: { globalThis: unknown } = { globalThis }; (box.globalThis as { Math: object }).Math = { min: (): number => Infinity }; }
export function count(start: number): number { let last = 0; for (let index = 0; index < Math.min(start, 10); index++) { last = index; } return last; }
