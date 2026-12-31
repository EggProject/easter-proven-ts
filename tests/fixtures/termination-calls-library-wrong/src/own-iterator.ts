class Numbers extends Iterator<number> {
  next(): IteratorResult<number> {
    new Numbers().toArray();
    return { done: true, value: 1 };
  }
}
export function f(): number[] {
  return new Numbers().toArray();
}
export class Endless extends Iterator<number, undefined, undefined> {
  readonly other: Endless = new Endless();
  next(): IteratorResult<number, undefined> {
    return { done: true, value: undefined };
  }
}
