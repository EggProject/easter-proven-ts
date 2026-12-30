export async function show(node: Element): Promise<number> {
  await Promise.resolve();
  let sum = 1;
  for (const child of [...node.children]) {
    sum += await show(child);
  }
  return sum;
}
