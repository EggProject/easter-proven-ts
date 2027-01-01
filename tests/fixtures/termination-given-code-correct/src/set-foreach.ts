export function f(values: ReadonlySet<number>, visit: (value: number) => void): void { values.forEach((value: number): void => { visit(value); }); }
