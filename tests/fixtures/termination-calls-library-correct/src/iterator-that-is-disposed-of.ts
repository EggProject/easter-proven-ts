class Steps extends Iterator<number, undefined, undefined> {
  closed = 0;
  next(): IteratorResult<number, undefined> {
    return { done: true, value: undefined };
  }
  return(): IteratorResult<number, undefined> {
    this.closed = 1;
    return { done: true, value: undefined };
  }
}
export function f(): void {
  new Steps()[Symbol.dispose]();
}
export function g(): void {
  using steps = new Steps();
  void steps.closed;
}
