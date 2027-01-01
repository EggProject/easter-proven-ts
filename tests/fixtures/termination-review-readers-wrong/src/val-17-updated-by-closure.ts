function* swing(): Generator<number> {
  let next = 0;
  const back = (): void => {
    next = 0;
  };
  while (true) {
    yield next;
    next += 1;
    back();
  }
}
function all(): number {
  for (const value of swing()) {
    if (value > 9) {
      return value;
    }
  }
  return 0;
}
all();

export {};
