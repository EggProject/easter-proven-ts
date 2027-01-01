export function totalOwnFunctionWrong(values: number[], up: boolean): void {
  const more = (value: number): number => { values.push(value); return value; };
  for (const value of values) { (up ? more : Math.floor)(value); }
}
