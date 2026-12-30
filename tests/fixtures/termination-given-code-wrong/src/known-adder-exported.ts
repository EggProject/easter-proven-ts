const all: number[] = [1];
export function each(values: readonly number[], visit: (value: number) => void): void { for (const value of values) { visit(value); } }
export function f(): void { each(all, (value: number): void => { all.push(value); }); }
