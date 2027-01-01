export function rejected(): Promise<never> {
  return Promise.reject(new RangeError("too large"));
}
export function rejectedText(): Promise<never> {
  return Promise.reject("too large");
}
export function byExecutor(): Promise<void> {
  return new Promise<void>((resolve: () => void, reject: (reason: Error) => void): void => {
    reject(new RangeError("too large"));
  });
}
export function byExecutorWrong(): Promise<void> {
  return new Promise<void>((resolve: () => void, reject: (reason: number) => void): void => {
    reject(7);
  });
}
export function aborted(controller: AbortController): void {
  controller.abort(new RangeError("too slow"));
}
export function abortedByText(controller: AbortController): void {
  controller.abort("too slow");
}
export function abortedSignal(): AbortSignal {
  return AbortSignal.abort(7);
}
