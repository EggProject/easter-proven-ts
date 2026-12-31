export interface Pair { readonly left?: Pair; readonly right?: Pair }
export function count(pair: Pair): number { const stack: Pair[] = [pair]; let n = 0; while (stack.length > 0) { const at = stack.pop(); if (at === undefined) { break; } n += 1; if (at.left !== undefined) { stack.push(at.left); } if (at.right !== undefined) { stack.push(at.right); } } return n; }
