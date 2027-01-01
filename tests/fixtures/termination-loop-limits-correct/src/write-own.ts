export function writeOwn(all: number[]): number {
  let count = 0;
  for (let index = 0; index < all.length; index++) {
    all[index] = 1;
    count = 1;
  }
  return count;
}
export const probe = (): unknown => writeOwn([1]);
