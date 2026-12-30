interface Held { readonly size: number }
const held: Held = Object.create({ get size(): number { return total(); } }) as Held;
export function total(): number { return held.size; }
export function run(): number { return total(); }
