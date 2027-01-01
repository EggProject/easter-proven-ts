async function pause(skip: boolean): Promise<void> {
  if (skip) {
    return;
  }
  await new Promise<void>((resolve: () => void): void => {
    setTimeout(resolve, 1);
  });
}
export async function poll(): Promise<void> {
  await pause(true);
  void poll();
}
