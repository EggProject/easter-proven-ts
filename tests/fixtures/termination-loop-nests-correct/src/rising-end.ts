export function risingEnd(all: readonly number[]): string[] {
  const count: string[] = [];
  for (let end = 0; end < all.length; end++) {
    for (let index = 0; index < end; index++) {
      count.push("b");
    }
  }
  return count;
}
export const probe = (): unknown => risingEnd([1, 2, 3]);
