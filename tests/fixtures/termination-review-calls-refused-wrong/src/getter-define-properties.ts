interface Held { size: number }
const key: string = String("size");
const held: Held = { size: 1 };
Object.defineProperties(held, { size: { get: (): number => total() } });
export function total(): number { return held.size; }
export function run(): number { return total(); }
