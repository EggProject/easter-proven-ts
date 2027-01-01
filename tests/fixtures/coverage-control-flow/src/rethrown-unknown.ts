export function guarded(run: () => void): void {
  try {
    run();
  } catch (error: unknown) {
    if (!(error instanceof Error)) {
      throw new Error("unexpected value", { cause: error });
    }
    throw error;
  }
}
export function unguarded(run: () => void): void {
  try {
    run();
  } catch (error: unknown) {
    throw error;
  }
}
export function guardedTheWrongWay(run: () => void): void {
  try {
    run();
  } catch (error: unknown) {
    if (error instanceof RangeError) {
      return;
    }
    throw error;
  }
}
