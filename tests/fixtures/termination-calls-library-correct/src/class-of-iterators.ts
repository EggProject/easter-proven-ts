class Steps extends Iterator<number, undefined, undefined> {
  count = 0;
  next(): IteratorResult<number, undefined> {
    this.count = 1;
    return { done: true, value: undefined };
  }
}
export class Written extends Iterator<number, undefined, undefined> {
  constructor(readonly limit: number) {
    super();
  }
  next(): IteratorResult<number, undefined> {
    return { done: true, value: undefined };
  }
}
export function run(steps: Steps): number {
  return steps.take(1).toArray().length;
}
export function made(): number {
  return new Written(3).limit;
}
