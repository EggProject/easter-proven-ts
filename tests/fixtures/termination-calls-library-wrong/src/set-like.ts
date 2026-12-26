class Keys {
  readonly size: number = 1;
  has(value: number): boolean {
    return new Set([value]).isSubsetOf(this);
  }
  keys(): Iterator<number> {
    return [1].values();
  }
}
export function f(): boolean {
  return new Set([1]).isSubsetOf(new Keys());
}
