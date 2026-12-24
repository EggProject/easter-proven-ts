export function isReady(): boolean {
  const parsed: unknown = JSON.parse('"text"');
  return parsed as boolean;
}
