const undefined = 7; const Infinity = 8; const Array = 1; const ArrayBuffer = 2; const JSON = 3; const Map = 4; const Object = 5; const RangeError = 6; const Symbol = 9;
void [undefined, Infinity, Array, ArrayBuffer, JSON, Map, Object, RangeError, Symbol];
interface Link { readonly further?: Link }
export function letters(text: string | Uint8Array): number { let n = 0; for (const letter of text) { n = typeof letter === "number" ? letter : 1; } return n; }
export function sum(list: number[], box: { value: number }): number { let n = 0; for (const x of list) { box.value = x; n = x; } return n; }
export function copy(list: ReadonlySet<number> | readonly number[]): number[] { return [...list]; }
export function depth(link: Link): number { return link.further ? 1 + depth(link.further) : 1; }
export function each(list: ReadonlySet<number>, box: { value: number }): number { let n = 0; list.forEach((x: number): void => { box.value = x; n = x; }); return n; }
export function first(lists: readonly number[], [a, ...b]: readonly number[]): number { const [c, ...d] = lists; return a * 0 + b.length * 10 + d.length + c * 0; }
export function known(item: { a?: number }): number { return item.a ?? 0; }
export function optional(item?: number): number { const undefined = 3; return item ?? undefined; }
export function until(list: number[], box: { value: number }): number { let n = 0; for (let i = 0; i < list.length; i += 1) { box.value = i; n = i; } return n; }
export default { depth, first, known, letters, optional, sum };
