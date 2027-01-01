async function sleep(): Promise<void> {
  return new Promise<void>((resolve: () => void): void => {
    setTimeout(resolve, 1000);
  });
}
export async function poll(): Promise<void> {
  await sleep();
  void poll();
}
