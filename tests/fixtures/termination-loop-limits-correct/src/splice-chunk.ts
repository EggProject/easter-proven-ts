export function spliceChunk(from: readonly string[]): string {
  const rest = [...from];
  let last = "";
  while (rest.length > 0) {
    const chunk = rest.splice(0, 100);
    last = chunk[0] ?? "";
  }
  return last;
}
export const probe = (): unknown => spliceChunk(["a"]);
