class Numbers extends Iterator<number> {
  next(): IteratorResult<number> {
    new Numbers().toArray();
    return { done: true, value: 1 };
  }
}
export function f(): number[] {
  return new Numbers().toArray();
}
