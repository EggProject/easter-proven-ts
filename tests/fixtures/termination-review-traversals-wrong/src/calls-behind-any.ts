function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export const all = (): number[] => {
  const hidden: any = ones();
  return Array.from(hidden);
};
