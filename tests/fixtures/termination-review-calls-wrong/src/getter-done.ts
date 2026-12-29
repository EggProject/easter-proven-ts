class Once {
  public [Symbol.iterator](): Iterator<number> {
    return { next(): IteratorResult<number> { return { get done(): false { run(); return false; }, value: 1 }; } };
  }
}
export function run(): void { const [first] = new Once(); void first; }
