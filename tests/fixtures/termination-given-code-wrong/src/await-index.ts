// The program shows every one of these additions, so none of them is counted.
const list: number[] = [1];
class Late { get then(): undefined { list.push(1); return undefined; } }
export async function byAGetter(): Promise<void> { for (let index = 0; index < list.length; index++) { await new Late(); } }
export async function inTheBody(given: number[]): Promise<void> { for (let index = 0; index < given.length; index++) { await Promise.resolve(); given.push(1); } }
let position = 0;
export function back(): void { position = 0; }
export async function withAnIndexOfTheModule(given: readonly number[]): Promise<void> { for (position = 0; position < given.length; position++) { await Promise.resolve(); } }
let limit = 5;
export function raise(): void { limit += 1; }
export async function withALimitOfTheModule(): Promise<void> { for (let index = 0; index < limit; index++) { await Promise.resolve(); } }
export async function aKeyInTheBody(left: Set<string>): Promise<void> { while (left.size > 0) { const [one] = left; if (one === undefined) { break; } left.delete(one); await Promise.resolve(); left.add(one); } }
