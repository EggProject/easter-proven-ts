interface Tree { readonly value: number; readonly childrenOf17: readonly Tree[] }
const held: Tree[] = [{ value: 1, childrenOf17: [{ value: 2, childrenOf17: [{ value: 3, childrenOf17: [] }] }, { value: 4, childrenOf17: [] }] }];
function more(): void { held.push({ value: 1, childrenOf17: [{ value: 2, childrenOf17: [{ value: 3, childrenOf17: [] }] }, { value: 4, childrenOf17: [] }] }); }
function drain(stack: Tree[]): number { while (stack.length > 0) { const node = stack.pop(); if (node === undefined) { return 1; } more(); stack.push(...node.childrenOf17); } return 1; }
export function run(): number { return drain(held); }
