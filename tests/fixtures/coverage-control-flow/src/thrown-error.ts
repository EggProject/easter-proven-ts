class PriceError extends RangeError {
  constructor(message: string) {
    super(message);
    this.name = "PriceError";
  }
}
function notFound(id: number): Error {
  return id < 0 ? new PriceError("negative id") : new Error("not found");
}
export function ofAClass(): never {
  throw new PriceError("too large");
}
export function ofAHelper(id: number): never {
  throw notFound(id);
}
export function withAStatus(): never {
  throw Object.assign(new Error("not found"), { status: 404 });
}
export function ofAnAssertion(): never {
  throw 7 as unknown as Error;
}
export function ofAStructure(): never {
  throw { message: "too large", name: "RangeError" };
}
