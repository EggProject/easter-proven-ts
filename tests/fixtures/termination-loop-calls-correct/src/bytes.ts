export function bytesLoop(texts: readonly string[]): number {
  let last = 0;
  for (const text of texts) {
    const bytes = new Uint8Array(4);
    bytes.fill(1);
    last = text === "" ? 0 : (bytes[0] ?? 0);
  }
  return last;
}
export const probe = (): unknown => bytesLoop(["a"]);
