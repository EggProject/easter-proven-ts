export async function report(names: string[], pause: () => Promise<number>): Promise<number> {
  const count = names.length;
  await pause();
  return count;
}

export async function clearNames(names: string[], pause: () => Promise<number>): Promise<void> {
  names.splice(0);
  await pause();
}
