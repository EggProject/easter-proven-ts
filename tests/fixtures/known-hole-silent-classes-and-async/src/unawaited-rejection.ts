export function started(run: () => Promise<void>): number {
  void run();
  return 1;
}
