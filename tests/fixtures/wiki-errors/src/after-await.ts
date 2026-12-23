export async function report(names: string[], pause: () => Promise<number>): Promise<number> {
  await pause();
  return names.length;
}
