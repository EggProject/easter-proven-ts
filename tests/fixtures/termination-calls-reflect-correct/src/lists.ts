// A function of the library that reads a list which Reflect.apply hands on.
export function copied(list: number[]): number {
  const copy: number[] = Reflect.apply(Array.from, Array, [list]);
  return copy.length;
}
export function changed(list: number[]): number {
  const copy: number[] = Reflect.apply(Array.from, Array, [
    list,
    (value: number): number => value + 1,
  ]);
  return copy.length;
}
export function chosen(first: number[], second: number[], isFirst: boolean): number {
  const copy: number[] = Reflect.apply(Array.from, Array, [isFirst ? first : second]);
  return copy.length;
}
export function object(pairs: [string, number][]): object {
  const made: object = Reflect.apply(Object.fromEntries, Object, [pairs]);
  return made;
}
