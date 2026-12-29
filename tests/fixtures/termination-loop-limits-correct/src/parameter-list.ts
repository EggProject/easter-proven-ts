export function parameterList(waiting: string[]): number {
  while (waiting.length > 0) {
    waiting.shift();
  }
  return 1;
}
export const probe = (): unknown => parameterList(["a"]);
