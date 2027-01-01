function* g(): Generator<any> {
  while (true) {
    yield ["a", "b"];
  }
}
export function f(): unknown {
  return Array.from(g() as any);
}
