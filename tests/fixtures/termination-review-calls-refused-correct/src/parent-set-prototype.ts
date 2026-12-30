interface Held { readonly size: number }
const held: Held = {} as Held; Object.setPrototypeOf(held, { get size(): number { return 2; } });
export function total(): number { return held.size; }
export function run(): number { return total(); }
