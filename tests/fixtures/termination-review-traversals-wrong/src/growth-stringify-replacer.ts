let kept: number[] = [];
const list = [1];
JSON.stringify(list, (key: string, value: unknown): unknown => {
  if (Array.isArray(value)) {
    kept = value as number[];
  }
  return value;
});
export function run(): void {
  for (const value of list) {
    kept.push(value);
  }
}
