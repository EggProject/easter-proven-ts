export async function show(node: Element): Promise<number> {
  const parts = await Promise.all(
    [...node.children].map((child: Element): Promise<number> => show(child)),
  );
  return parts.reduce((sum: number, part: number): number => sum + part, 1);
}
