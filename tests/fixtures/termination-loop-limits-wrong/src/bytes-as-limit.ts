export function bytesAsLimit(sizes: Float64Array): number {
  let index = 0;
  let count = 0;
  while (index < (sizes[0] ?? 0)) {
    index++;
    sizes[0] = index + 5;
    count = 1;
  }
  return count;
}
export const probe = (): unknown => bytesAsLimit(new Float64Array([5]));
