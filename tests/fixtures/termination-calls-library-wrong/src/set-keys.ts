class Keys {
  readonly size: number = 1;
  has(value: number): boolean {
    return value > 0;
  }
  keys(): Iterator<number> {
    new Set([1]).union(this);
    return [1].values();
  }
}
export function f(): Set<number> {
  return new Set([1]).union(new Keys());
}
