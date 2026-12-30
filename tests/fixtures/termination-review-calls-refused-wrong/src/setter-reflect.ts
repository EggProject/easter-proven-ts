interface Held { size: number }
const held: Held = { set size(value: number) { void (value + step()); } };
function step(): number { Reflect.set(held, "size", 2); return 1; }
export function run(): number { return step(); }
