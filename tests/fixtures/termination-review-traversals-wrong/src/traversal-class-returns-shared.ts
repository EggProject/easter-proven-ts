const shared = new Set<number>([1]);
class Same {
  public constructor() {
    return shared as unknown as Same;
  }
}
export function run(): void {
  for (const value of shared) {
    (new Same() as unknown as Set<number>).add(value + 1);
  }
}
