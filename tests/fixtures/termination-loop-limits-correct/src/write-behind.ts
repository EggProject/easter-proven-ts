export function writeBehind(all: number[]): number {
  let count = 0;
  for (let index = 0; index < all.length; index++) {
    all[5] = 1;
    count = 1;
  }
  return count;
}
export const probe = (): unknown => writeBehind([1]);
