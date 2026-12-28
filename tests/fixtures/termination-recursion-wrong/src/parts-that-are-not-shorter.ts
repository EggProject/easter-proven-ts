// CP200: none of these parts is shorter in every call.
export function everything(values: readonly number[]): number { return values.length === 0 ? 0 : 1 + everything(values.slice(0)); }
export function theLast(values: readonly number[]): number { return values.length === 0 ? 0 : 1 + theLast(values.slice(-1)); }
export function fromAnywhere(values: readonly number[], at: number): number { return values.length === 0 ? 0 : 1 + fromAnywhere(values.slice(at), at); }
export function halfOfOne(values: readonly number[]): number { return values.length === 0 ? 0 : 1 + halfOfOne(values.slice(Math.floor(values.length / 2))); }
export function lastLetter(text: string): number { return text === "" ? 0 : 1 + lastLetter(text.slice(-1)); }
export function keepsAll(values: readonly number[]): number { return values.length === 0 ? 0 : 1 + keepsAll(values.filter((value: number): boolean => value > 0)); }
export function putBack(values: readonly number[]): number { const [first, ...others] = values; return first === undefined ? 0 : 1 + putBack([...others, first]); }
export function growsBetween(values: readonly number[]): number { const others = values.slice(1); others.push(1); return values.length === 0 ? 0 : 1 + growsBetween(others); }
export function growsUnderAnotherName(values: readonly number[]): number { const others = values.slice(1); const same = others; same.push(1); return values.length === 0 ? 0 : 1 + growsUnderAnotherName(others); }
export function popsAnother(values: number[], others: number[]): number { others.pop(); return values.length === 0 ? 0 : 1 + popsAnother(values, others); }
export function popsOnOneWay(values: number[], go: boolean): number { if (values.length === 0) { return 0; } if (go) { values.pop(); } return popsOnOneWay(values, go); }
export function holdsUndefined(values: readonly (number | undefined)[]): number { const [first, ...others] = values; return first === undefined ? holdsUndefined(others) : 0; }
export function swapsText(left: string, right: string): number { return left === "" ? 0 : swapsText(right + "a", left.slice(1)); }
