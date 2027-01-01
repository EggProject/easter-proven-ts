class Names extends Array<number> {
  public again(): number {
    return (
      this.flatMap((name: number): number[] => [name]).length +
      (this.map((name: number): number => name) as unknown as Names).again()
    );
  }
}
export function run(): number {
  return new Names(1, 2).again();
}
