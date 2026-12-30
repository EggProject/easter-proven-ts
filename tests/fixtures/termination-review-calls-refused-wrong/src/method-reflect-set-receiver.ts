interface Held { step: () => number }
const key: string = String("step");
const held: Held = { step: (): number => 1 };
Reflect.set({}, "step", (): number => total(), held);
export function total(): number { return held.step(); }
export function run(): number { return total(); }
