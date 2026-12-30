interface Held { step: () => number }
const key: string = String("step");
const held: Held = { step: (): number => 1 };
Object.defineProperty(held, "step", { value: (): number => 2 });
export function total(): number { return held.step(); }
export function run(): number { return total(); }
