export function f(list: readonly number[], again: boolean): number { return again ? list.map((one: number): number => f([one], false)).length : list.length; }
