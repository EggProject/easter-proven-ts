export interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function walk({ value, children }: Tree): number { let sum = value; for (const child of children) { sum = walk(child); } return sum; }
export function run(): number { return walk({ value: 1, children: [{ value: 2, children: [] }] }); }
