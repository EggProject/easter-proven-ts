const graph = new Map<number, [number]>([[0, [1]]]);
export function run(): void {
  for (const [next] of graph.values()) {
    graph.set(next, [next + 1]);
  }
}
