export async function report(names: string[], pause: () => Promise<number>): Promise<number> {
  const count = names.length;
  await pause();
  return count;
}
