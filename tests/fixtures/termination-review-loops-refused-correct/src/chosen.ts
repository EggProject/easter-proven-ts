export function totalClassesCorrect(values: readonly number[], weak: boolean): number {
  const made: new () => object = weak ? WeakSet : Set;
  let sum = 0;
  for (const value of values) { new made(); sum += 1; }
  return sum;
}

export function totalFunctionsCorrect(values: readonly number[], up: boolean): number {
  let sum = 0;
  for (const value of values) { sum += (up ? Math.ceil : Math.floor)(value); }
  return sum;
}

export function totalFunctionsWhileCorrect(values: readonly number[], up: boolean): void {
  let at = 0;
  while (at < values.length) { (up ? Math.ceil : Math.floor)(1.5); at += 1; }
}
