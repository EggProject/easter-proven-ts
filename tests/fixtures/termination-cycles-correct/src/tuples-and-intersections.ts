interface Pair { readonly children: readonly [Pair, Pair] | readonly [] }
export function firstOf(pair: Pair): number { const child = pair.children[0]; return child === undefined ? 1 : 1 + firstOf(child); }
export function namesOf(pair: Pair): number { return pair.children.map(namesOf).length; }
export function countWithStack(pair: Pair): number { const stack: Pair[] = [pair]; let count = 0; for (let node = stack.pop(); node !== undefined; node = stack.pop()) { count += 1; stack.push(...node.children); } return count; }
export function countWithQueue(pair: Pair): number { const queue: Pair[] = [pair]; let count = 0; while (queue.length > 0) { const node = queue.shift(); if (node === undefined) { break; } count += 1; queue.push(...node.children); } return count; }
export function ownPairs(): number { const leaf: Pair = { children: [] }; const pair: Pair = { children: [leaf, leaf] }; return firstOf(pair) + namesOf(pair) + countWithStack(pair) + countWithQueue(pair); }

interface Named { readonly name: string }
type Entry = Named & { readonly entries: readonly Entry[] };
export function countEntries(entry: Entry): number { let count = 1; for (const one of entry.entries) { count += countEntries(one); } return count; }
export const depthOf = function depth(entry: Entry): number { return entry.entries.reduce((deepest: number, one: Entry): number => Math.max(deepest, depth(one)), 0); };
export function ownEntries(): number { const entry: Entry = { name: "a", entries: [{ name: "b", entries: [] }] }; return countEntries(entry) + depthOf(entry); }
