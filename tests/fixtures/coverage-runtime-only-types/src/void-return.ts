export function nothing(): void {
  const parsed: unknown = JSON.parse("5");
  return parsed as void;
}
