interface Held { size: number; other(): number }
const held: Held = { size: 1, other: (): number => 2 };
Object.defineProperty(held, "size", { get(this: Held): number { return this.other(); } });
function step(): number { return held.size; }
export function run(): number { return step(); }
