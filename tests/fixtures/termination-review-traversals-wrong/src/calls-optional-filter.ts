function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function run(isOn: boolean): number {
  const made = isOn ? ones() : undefined;
  const kept = made?.filter((v: number): boolean => v === 2);
  return kept?.next().value ?? 0;
}
