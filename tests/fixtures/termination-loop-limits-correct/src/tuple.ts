export function tuple(list: readonly [number, number]): number {
  let count = 0;
  for (let index = 0; index < list.length; index++) {
    count = 1;
  }
  return count;
}
export const probe = (): unknown => tuple([1, 2]);
