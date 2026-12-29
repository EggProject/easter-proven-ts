interface Plant { branches: Plant[] }
export function visit(root: Plant, counter: { count: number }): number {
  const open: Plant[] = [root];
  while (open.length > 0) {
    const t = open.pop();
    if (t !== undefined) { for (const c of t.branches) { open.push(c); } }
    counter.count = 1;
  }
  return 1;
}
export default { visit };
