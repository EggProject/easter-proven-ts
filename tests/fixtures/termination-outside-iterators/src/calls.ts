// Spreads and functions of the library that read an iterator to its end.
export function spread(values: readonly number[]): number { return [...values].length; }
export function given(values: readonly number[]): number { return Math.max(...values); }
export function from(values: readonly number[]): number { return Array.from(values).length; }
export function mapped(values: readonly number[]): number { return Array.from(values, (value: number): number => value).length; }
export function set(values: readonly number[]): number { return new Set(values).size; }
export function map(values: readonly (readonly [number, number])[]): number { return new Map(values).size; }
export function entries(values: readonly (readonly [string, number])[]): object { return Object.fromEntries(values); }
export function array(values: readonly number[]): Uint8Array { return new Uint8Array(values); }
export function grouped(values: readonly number[]): number { return Map.groupBy(values, (value: number): number => value).size; }
export function iterator(values: readonly number[]): number { return Iterator.from(values).toArray().length; }
export function union(values: ReadonlySet<number>, other: ReadonlySet<number>): number { return values.union(other).size; }
export function all(values: readonly Promise<number>[]): void { void Promise.all(values); }
export function spreadSet(values: ReadonlySet<number>): number { return [...values].length; }
export function heritage(values: readonly number[]): number { class Own extends Set<number> {} return new Own(values).size; }
export function weak(values: readonly object[]): boolean { return new WeakSet(values).has(values); }
export function aggregate(values: readonly Error[]): number { return new AggregateError(values).errors.length; }
export async function settled(values: readonly number[]): Promise<number> { return (await Promise.all(values)).length; }
export function flat(values: ReadonlySet<ReadonlySet<number>>): number { return values.values().flatMap((inner: ReadonlySet<number>): readonly number[] => [inner.size]).toArray().length; }
export function flatOther(values: ReadonlySet<number>, other: readonly number[]): number { return values.values().flatMap((value: number): readonly number[] => other).toArray().length; }
export function subset(values: ReadonlySet<number>, other: ReadonlySet<number>): boolean { return values.isSubsetOf(other); }
export function superset(values: ReadonlySet<number>, other: ReadonlySet<number>): boolean { return values.isSupersetOf(other); }
export function fromTwo(values: ReadonlySet<number>): Set<number> { return new Set([...values, ...values.keys()]); }
export function template(values: readonly number[]): string { return String.raw({ raw: [] }, ...values); }
export function typed(values: Float64Array): number { return [...values].length + Array.from(values).length + new Set(values).size; }
export function textSpread(value: unknown): number { const text = value as string; return [...text].length; }
