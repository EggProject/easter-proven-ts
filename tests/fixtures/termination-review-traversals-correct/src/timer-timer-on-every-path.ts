function sleep(milliseconds: number): Promise<void> {
  return new Promise((resolve: () => void): void => {
    setTimeout(resolve, milliseconds);
  });
}
async function late(isDone: boolean): Promise<void> {
  await sleep(1);
  if (isDone) {
    return;
  }
}
export async function poll(isDone: boolean): Promise<void> {
  await late(isDone);
  void poll(isDone);
}
