interface Held { readonly size: number }
const held: Held = {} as Held; Reflect.set(held, "__proto__", { get size(): number { return total(); } });
export function total(): number { return held.size; }
export function run(): number { return total(); }
