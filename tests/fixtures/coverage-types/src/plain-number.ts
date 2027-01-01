export function amount(): number {
  const parsed: unknown = JSON.parse('"text"');
  return parsed as number;
}
