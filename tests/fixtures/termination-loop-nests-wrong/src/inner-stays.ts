export function innerStays(): number {
  let count = 0;
  for (let end = 3; end > 0; end--) {
    for (let index = 0; index < end; index += 0) {
      count = 1;
    }
  }
  return count;
}
export const probe = (): unknown => innerStays();
