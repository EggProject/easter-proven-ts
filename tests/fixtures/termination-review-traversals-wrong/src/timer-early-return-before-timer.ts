function sleep(milliseconds: number): Promise<void> {
  return new Promise((resolve: () => void): void => {
    setTimeout(resolve, milliseconds);
  });
}
async function early(isDone: boolean): Promise<void> {
  if (isDone) {
    return;
  }
  await sleep(1);
}
export async function poll(isDone: boolean): Promise<void> {
  await early(isDone);
  void poll(isDone);
}
