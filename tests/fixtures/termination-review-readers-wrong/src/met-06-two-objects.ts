type Source = { three(): Generator<number> };
const box: Source = {
  *three(): Generator<number> {
    yield 1;
  },
};
const second: Source = {
  *three(): Generator<number> {
    while (true) {
      yield 1;
    }
  },
};
function own(first: boolean): number[] {
  const chosen = first ? box : second;
  return [...chosen.three()];
}
own(false);

export {};
