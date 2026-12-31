class Steps extends Iterator<number, undefined, undefined> {
  next(): IteratorResult<number, undefined> {
    return { done: true, value: undefined };
  }
  return(): IteratorResult<number, undefined> {
    this[Symbol.dispose]();
    return { done: true, value: undefined };
  }
}
export function f(): void {
  new Steps().return();
}
