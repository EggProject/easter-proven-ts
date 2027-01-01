export function guarded(error: Error): never {
  if (!(error instanceof Error)) {
    throw new TypeError("no error");
  }
  throw error;
}
export function ofAParameter(error: Error): never {
  throw error;
}
