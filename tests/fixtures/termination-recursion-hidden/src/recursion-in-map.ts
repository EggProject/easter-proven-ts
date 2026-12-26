export function f(values: readonly number[]): number[] { return values.map((value: number): number => f(values).length); }
