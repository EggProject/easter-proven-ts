interface Tree { readonly value: number; readonly children: Tree[]; readonly left?: Tree }
export function f(queue: Tree[]): number { let n = 0; while (queue.length > 0) { const one = queue.shift(); if (one === undefined) { break; } n++; for (const child of one.children) { queue.push(child); } } return n; }
