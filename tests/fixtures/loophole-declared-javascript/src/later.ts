export async function later(): Promise<number> {
  const loaded: { readonly lowest: () => number } = await import("./lowest");
  return loaded.lowest();
}
