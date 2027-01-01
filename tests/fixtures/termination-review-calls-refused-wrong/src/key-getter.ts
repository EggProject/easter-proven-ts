const key: string = String("size");
const held: { [name: string]: number } = { get [key](): number { return total(); } };
export function total(): number { return held.size ?? 0; }
export function run(): number { return total(); }
