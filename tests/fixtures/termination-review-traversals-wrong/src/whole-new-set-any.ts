function* g(): Generator<any> {
  while (true) {
    yield 1;
  }
}
export function f(): unknown {
  const x: any = g();
  return new Set(x);
}
