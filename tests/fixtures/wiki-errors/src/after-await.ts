async function report(names: string[], pause: () => Promise<number>): Promise<number> {
  await pause();
  return names.length;
}

export function clearedDuringReport(
  names: string[],
  pause: () => Promise<number>,
): Promise<number> {
  const count = report(names, pause);
  names.splice(0);
  return count;
}
