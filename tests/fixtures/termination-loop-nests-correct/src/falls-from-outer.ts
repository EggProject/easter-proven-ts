export function fallsFromOuter(all: readonly number[]): string[] {
  const count: string[] = [];
  for (let one = 0; one < all.length; one++) {
    for (let two = one; two > 0; two--) {
      count.push("b");
    }
  }
  return count;
}
export const probe = (): unknown => fallsFromOuter([1, 2, 3]);
