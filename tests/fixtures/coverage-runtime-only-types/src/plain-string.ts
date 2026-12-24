export function name(): string {
  const parsed: unknown = JSON.parse("5");
  return parsed as string;
}
