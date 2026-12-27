async function report(names: string[], pause: () => Promise<number>): Promise<number> {
  await pause();
  return names.length;
}

export async function clearedAfterReport(
  names: string[],
  pause: () => Promise<number>,
): Promise<number> {
  const count = await report(names, pause);
  names.splice(0);
  return count;
}
