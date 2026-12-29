const sleep = (ms: number): Promise<void> =>
  new Promise((resolve: () => void): void => {
    setTimeout(resolve, ms);
  });
async function fails(): Promise<void> {
  if (Number("1") === 1) {
    throw new Error("no");
  }
  await sleep(1);
}
async function early(): Promise<void> {
  try {
    await fails();
  } catch {}
}
export async function poll(): Promise<void> {
  await early();
  void poll();
}
