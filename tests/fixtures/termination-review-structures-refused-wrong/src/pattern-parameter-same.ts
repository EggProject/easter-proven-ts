interface Tree { readonly value: number; readonly childrenOf44: readonly Tree[] }
function walk({ value, childrenOf44 }: Tree): number { let sum = value; for (const child of childrenOf44) { sum = walk({ value: child.value, childrenOf44 }); } return sum; }
export function run(): number { return walk({ value: 1, childrenOf44: [{ value: 2, childrenOf44: [] }] }); }
