interface Tree { readonly value: number; readonly children: readonly Tree[] }
export function f(all: readonly Tree[], seen: () => void): number { let n = 0; const list: (Tree | undefined)[] = [undefined, undefined, ...all]; for (const one of list) { n++; if (one !== undefined) { list.push(undefined, ...one.children, undefined); } seen(); } return n; }
