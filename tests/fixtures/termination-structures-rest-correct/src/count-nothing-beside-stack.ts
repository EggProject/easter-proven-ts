interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function f(all: readonly Tree[]): number { let n = 0; const stack: (Tree | undefined)[] = [...all]; while (stack.length > 0) { const one = stack.pop(); n++; if (one !== undefined) { stack.push(...one.children, undefined, undefined); } } return n; }
