export function nonNull(list: NonNullable<number[]>): number {
  let count = 0;
  for (let index = 0; index < list.length; index++) {
    count = 1;
  }
  return count;
}
export const probe = (): unknown => nonNull([1]);
