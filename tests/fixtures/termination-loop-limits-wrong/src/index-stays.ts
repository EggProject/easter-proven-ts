export function indexStays(list: Readonly<number[]>): number {
  let count = 0;
  for (let index = 0; index < list.length; index += 0) {
    count = 1;
  }
  return count;
}
export const probe = (): unknown => indexStays([1]);
