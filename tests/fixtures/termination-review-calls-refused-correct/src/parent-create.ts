interface Held { readonly size: number }
const held: Held = Object.create({ get size(): number { return 2; } }) as Held;
export function total(): number { return held.size; }
export function run(): number { return total(); }
