interface Tree { readonly kids: readonly Tree[] }
export function walk([first, ...others]: readonly Tree[], ...more: readonly Tree[]): number { let n = others.length + more.length; for (const kid of others) { n += walk(kid.kids); } if (first !== undefined) { n += walk(first.kids); } return n; }
export const arrowWalk = ([first, ...others]: readonly Tree[], ...more: readonly Tree[]): number => others.length + more.length + (first === undefined ? 0 : arrowWalk(first.kids)) + (others[0] === undefined ? 0 : arrowWalk(others[0].kids));
