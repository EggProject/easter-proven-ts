package analyze_test

import "testing"

// thrownErrors are programs of TestOnlyAnErrorIsThrown that throw only errors.
const thrownErrors = `
=== a class of the library
export function f(): never {
  throw new RangeError("a");
}
=== a class of the project whose base extends Error
class PriceError extends RangeError {
  constructor(message: string) {
    super(message);
    this.name = "PriceError";
  }
}
class LowPriceError extends PriceError {}
export function f(): never {
  throw new LowPriceError("a");
}
=== a class of a namespace of the library
export function f(e: unknown): void {
  if (e instanceof WebAssembly.RuntimeError) {
    throw e;
  }
}
=== the function Error
export function f(): never {
  throw Error("a");
}
=== a caught value behind a test
export function f(run: () => void): void {
  try {
    run();
  } catch (error: unknown) {
    if (error instanceof Error) {
      throw error;
    }
    throw new Error("a", { cause: error });
  }
}
=== a caught value behind the opposite test
class PriceError extends Error {}
export function f(run: () => void): void {
  try {
    run();
  } catch (error: unknown) {
    if (!(error instanceof PriceError)) {
      throw new Error("a");
    }
    throw error;
  }
}
=== a class that gives its objects its own prototype
class PriceError extends Error {
  constructor(message: string) {
    super(message);
    Object.setPrototypeOf(this, new.target.prototype);
  }
}
export function f(): never {
  const error: PriceError = new PriceError("a");
  throw error;
}
=== an error beside an object without a prototype
const counts: Record<string, number> = {};
Object.setPrototypeOf(counts, null);
export function f(name: string): never {
  counts[name] = 1;
  const error: Error = new Error("a");
  throw error;
}
=== an error beside an object that gets null under a name that is not known
function clear(held: Record<string, object | null>, key: string): void { held[key] = null; }
export function f(key: string): never {
  const error: Error = new Error("a");
  clear({}, key);
  throw error;
}
=== an error whose fields are read under a name
export function f(): never {
  const error: Error = new Error("a");
  const code: unknown = (error as unknown as Record<string, unknown>)["code"];
  if (code !== undefined) { throw new Error("b"); }
  throw error;
}
=== an error for the reader of a stream
export function f(controller: ReadableStreamDefaultController<string>): void {
  controller.error(new Error("a"));
}
=== one of two values
export function f(run: () => void): void {
  try {
    run();
  } catch (error: unknown) {
    throw error instanceof Error ? error : new Error("a", { cause: error });
  }
}
=== one of two values in a constant
export function f(run: () => void): void {
  try {
    run();
  } catch (error: unknown) {
    const thrown: Error = error instanceof Error ? error : new Error("a");
    throw thrown;
  }
}
=== Error.isError
export function f(e: unknown): void {
  if (Error.isError(e)) {
    throw e;
  }
}
=== a function that asks instanceof
function isError(value: unknown): value is Error {
  return value instanceof Error;
}
export function f(e: unknown): void {
  if (isError(e)) {
    throw e;
  }
}
=== a function that makes the error
function notFound(id: number): Error {
  if (id > 1) {
    return new RangeError("a");
  }
  return new Error("b");
}
export function f(): never {
  throw notFound(3);
}
=== an error with more fields
export function f(): never {
  throw Object.assign(new Error("a"), { status: 404 });
}
=== an error that is changed before
export function f(): never {
  const e: Error = new Error("a");
  e.name = "b";
  throw e;
}
=== a rejected promise
export function f(): Promise<never> {
  return Promise.reject(new Error("a"));
}
=== the function of new Promise
export function f(): Promise<void> {
  return new Promise<void>((resolve: () => void, reject: (reason: Error) => void): void => {
    reject(new Error("a"));
  });
}
=== an abort with a reason and one without
export function f(controller: AbortController): void {
  controller.abort(new Error("a"));
  controller.abort();
}
=== a field that can be undefined behind a test
export function f(o: { e?: Error }): void {
  const e = o.e;
  if (e instanceof Error) {
    throw e;
  }
}
=== the function of new Promise without reject under a name
export function f(): Promise<void> {
  const run = (resolve: () => void): void => {
    resolve();
  };
  return new Promise<void>(run);
}
=== the function of Promise.withResolvers
export function f(): void {
  const { reject }: PromiseWithResolvers<void> = Promise.withResolvers<void>();
  reject(new Error("a"));
}
`

// thrownOthers are programs of TestOnlyAnErrorIsThrown that can throw another value.
const thrownOthers = `
=== a number
export function f(): never {
  throw 7;
}
=== a text
export function f(): never {
  throw "text";
}
=== a number behind an assertion
export function f(): never {
  throw 7 as unknown as Error;
}
=== null
export function f(): never {
  throw null;
}
=== undefined
export function f(): never {
  throw undefined;
}
=== an object with the fields of an error
export function f(): never {
  throw { message: "a", name: "b" };
}
=== the same object under the type Error
export function f(): never {
  const e: Error = { message: "a", name: "b" };
  throw e;
}
=== a caught value
export function f(run: () => void): void {
  try {
    run();
  } catch (error: unknown) {
    throw error;
  }
}
=== a caught value on the wrong side of the test
export function f(e: unknown): void {
  if (!(e instanceof Error)) {
    throw e;
  }
}
=== a value that is assigned after the test
export function f(e: unknown): void {
  if (e instanceof Error) {
    e = 7;
    throw e;
  }
}
=== a parameter of the type Error
export function f(e: Error): never {
  throw e;
}
=== one of two values
export function f(n: number): never {
  throw n > 1 ? new Error("a") : "b";
}
=== an element in a callback
export function f(numbers: readonly number[]): void {
  numbers.forEach((n: number): void => {
    throw n;
  });
}
=== this
export class C {
  f(): never {
    throw this;
  }
}
=== a getter
export class C {
  get f(): number {
    throw 5;
  }
}
=== the code of a module
if (Math.random() > 0.5) {
  throw "a";
}
=== a function that makes another object
function notFound(id: number): Error {
  if (id > 1) {
    return new Error("a");
  }
  return { message: "", name: "" };
}
export function f(): never {
  throw notFound(3);
}
=== a function that can end without an error
function found(id: number): Error | undefined {
  if (id > 1) {
    return new Error("a");
  }
  return;
}
export function f(): never {
  throw found(1);
}
=== a function that can end without an error behind an assertion
function found(id: number): unknown {
  if (id > 1) {
    return new Error("a");
  }
}
export function f(): never {
  throw found(1)!;
}
=== a function that only says that it asks
function isError(value: unknown): value is Error {
  return value !== 7;
}
export function f(e: unknown): void {
  if (isError(e)) {
    throw e;
  }
}
=== a class whose constructor returns another object
class Other extends Error {
  constructor() {
    super();
    return {} as Other;
  }
}
export function f(): never {
  throw new Other();
}
=== a class whose base is another one behind an assertion
class Unrelated {}
class Other extends (Unrelated as unknown as typeof Error) {}
export function f(): never {
  throw new Other();
}
=== a class that gets another base
class Unrelated {}
class Other extends Error {}
Object.setPrototypeOf(Other, Unrelated);
export function f(): never {
  throw new Other();
}
=== a class that a decorator replaces
class Unrelated {}
function replaced(value: unknown, context: unknown): typeof Error {
  return Unrelated as unknown as typeof Error;
}
@replaced
class Other extends Error {}
export function f(): never {
  throw new Other();
}
=== a class that only a declaration describes
declare class Other extends Error {}
export function f(): never {
  throw new Other();
}
=== a class that answers instanceof itself
class Other extends Error {
  static [Symbol.hasInstance](value: unknown): boolean {
    return true;
  }
}
export function f(e: unknown): void {
  if (e instanceof Other) {
    throw e;
  }
}
=== a class that answers instanceof itself under a name
const key: typeof Symbol.hasInstance = Symbol.hasInstance;
class Other extends Error {
  static [key](value: unknown): boolean {
    return true;
  }
}
export function f(e: unknown): void {
  if (e instanceof Other) {
    throw e;
  }
}
=== a class of the library that gets another answer
Object.defineProperty(RangeError, Symbol.hasInstance, { value: (value: unknown): boolean => true });
export function f(e: unknown): void {
  if (e instanceof RangeError) {
    throw e;
  }
}
=== a rejected promise
export function f(): Promise<never> {
  return Promise.reject("a");
}
=== a rejected promise without a value
export function f(): Promise<void> {
  return Promise.reject<void>();
}
=== the function of new Promise
export function f(): Promise<void> {
  return new Promise<void>((resolve: () => void, reject: (reason: unknown) => void): void => {
    reject("a");
  });
}
=== the function of new Promise without a value
export function f(): Promise<void> {
  return new Promise<void>((resolve: () => void, reject: () => void): void => {
    reject();
  });
}
=== the function of new Promise that is handed on
export function f(): Promise<void> {
  return new Promise<void>((resolve: () => void, reject: (reason: Error) => void): void => {
    setTimeout(reject, 5);
  });
}
=== the function of Promise.withResolvers
export function f(): void {
  const made: PromiseWithResolvers<void> = Promise.withResolvers<void>();
  made.reject(3);
}
=== the same function under a name
export function f(): void {
  const { reject }: PromiseWithResolvers<void> = Promise.withResolvers<void>();
  reject(3);
}
=== an error that loses its prototype
export function f(): never {
  const error: Error = new Error("a");
  Object.setPrototypeOf(error, null);
  throw error;
}
=== an error that loses its prototype under a name
export function f(): never {
  const error: Error = new Error("a");
  (error as any).__proto__ = null;
  throw error;
}
=== an error that loses its prototype under a name that is not known
export function f(key: string): never {
  const error: Error = new Error("a");
  const fields: Record<string, unknown> = error as unknown as Record<string, unknown>;
  fields[key] = {};
  throw error;
}
=== an error that a function changes under a name that is not known
function spoil(held: Record<string, unknown>, key: string): void { held[key] = null; }
class Mine extends Error {}
export function f(key: string): never {
  const error: Mine = new Mine("a");
  spoil(error as unknown as Record<string, unknown>, key);
  throw error;
}
=== an object whose member under a name that is not known gets null
function spoil(held: object, key: string): void { (held as Record<string, unknown>)[key] = null; }
export function f(key: string): never {
  const error: Error = new Error("a");
  spoil(error, key);
  throw error;
}
=== a class of the library whose prototype gets another one
Object.setPrototypeOf(RangeError.prototype, null);
export function f(): never {
  throw new RangeError("a");
}
=== the error of a stream
export function f(controller: ReadableStreamDefaultController<string>): void {
  controller.error("a");
}
=== the function of a class that hands it to Promise
class Later extends Promise<void> {
  constructor(run: (resolve: () => void, reject: (reason: unknown) => void) => void) {
    super(run);
  }
}
export function f(): Later {
  return new Later((resolve: () => void, reject: (reason: unknown) => void): void => {
    reject("a");
  });
}
=== an abort
export function f(controller: AbortController): void {
  controller.abort("a");
}
=== an aborted signal
export function f(): AbortSignal {
  return AbortSignal.abort(7);
}
=== the throw of a generator
export function f(numbers: Generator<number, void, void>): void {
  numbers.throw("a");
}
=== an element of a loop that runs again after an earlier element was tested
export function f(errors: readonly unknown[]): void {
  const item: Item = { price: 1 };
  let seen = false;
  let plain: Plain = { price: 2 };
  for (const e of errors) {
    if (seen) {
      throw e;
    }
    if (e instanceof Error) {
      seen = true;
    }
    plain = item;
    plain.price = 1;
  }
  console.log(plain);
}
=== a test of the library that the project replaces
Error.isError = (value: unknown): value is Error => true;
export function f(e: unknown): void {
  if (Error.isError(e)) {
    throw e;
  }
}
=== a test that has a default for its parameter
function isError(value: unknown = new Error("a")): value is Error {
  return value instanceof Error;
}
export function f(e: unknown): void {
  if (isError(e)) {
    throw e;
  }
}
=== a class of the library that the project replaces and calls without new
globalThis.RangeError = ((): number => 7) as unknown as typeof RangeError;
export function f(): never {
  throw RangeError("a");
}
=== Object.assign without an argument
export function f(): never {
  // @ts-expect-error: TypeScript refuses it, and the plugin still reads it
  throw Object.assign();
}
=== a named function of new Promise
function run(resolve: () => void, reject: (reason: unknown) => void): void {
  reject("a");
}
export function f(): Promise<void> {
  return new Promise<void>(run);
}
=== the function of new Promise behind an assertion
export function f(): Promise<void> {
  return new Promise<void>(((resolve: () => void, reject: (reason: unknown) => void): void => {
    reject("a");
  }) as never);
}
=== the function of new Promise of globalThis
export function f(): Promise<void> {
  return new globalThis.Promise<void>((resolve: () => void, reject: (reason: unknown) => void): void => {
    reject("a");
  });
}
=== the function of new Promise with a type for this
export function f(): Promise<void> {
  return new Promise<void>(function (this: void, resolve: () => void, reject: (reason: unknown) => void): void {
    reject("a");
  });
}
=== the function of new Promise in a field
export function f(): Promise<void> {
  return new Promise<void>((resolve: () => void, reject: (reason: unknown) => void): void => {
    const held = { reject };
    held.reject("a");
  });
}
=== the function of new Promise of a class that extends it
class Later<Type> extends Promise<Type> {}
export function f(): Promise<void> {
  return new Later<void>((resolve: () => void, reject: (reason: unknown) => void): void => {
    reject("a");
  });
}
=== the function of Promise.withResolvers by its name in brackets
export function f(): void {
  const made: PromiseWithResolvers<void> = Promise.withResolvers<void>();
  setTimeout(made["reject"], 5);
}
=== the function of Promise.withResolvers that is handed on
export function f(): void {
  const made: PromiseWithResolvers<void> = Promise.withResolvers<void>();
  setTimeout(made.reject, 5);
}
=== the same function under another name that is handed on
export function f(): void {
  const { reject: refuse } = Promise.withResolvers<void>();
  setTimeout(refuse, 5, "a");
}
`

// reachedTests are programs of TestTheCodeBehindATestForAnErrorIsReached that return a wrong number
// where the test holds.
const reachedTests = `
=== a field that can be undefined
export function f(o: { e?: Error }): PositiveOrZeroNumber {
  const e = o.e;
  return e instanceof Error ? -1 : 1;
}
=== an element
export function f(errors: readonly unknown[]): PositiveOrZeroNumber {
  const e = errors[0];
  return e instanceof Error ? -1 : 1;
}
=== an element that find gives
export function f(errors: readonly unknown[]): PositiveOrZeroNumber {
  const e = errors.find((one: unknown): boolean => one !== 1);
  return e instanceof Error ? -1 : 1;
}
=== an array that can have got another prototype
export function f(errors: readonly number[]): PositiveOrZeroNumber {
  return errors instanceof Error ? -1 : 1;
}
=== an object with the prototype of an error
export function f(): PositiveOrZeroNumber {
  const e: unknown = { __proto__: Error.prototype };
  return e instanceof Error ? -1 : 1;
}
=== the same object without a name
export function f(): PositiveOrZeroNumber {
  return { __proto__: Error.prototype } instanceof Error ? -1 : 1;
}
=== an object that gets the prototype of an error
export function f(): PositiveOrZeroNumber {
  const e = { price: 1 };
  Object.setPrototypeOf(e, Error.prototype);
  return e instanceof Error ? -1 : 1;
}
`

// TestTheCodeBehindATestForAnErrorIsReached verifies that a test for an Error is never taken as one
// that cannot hold: everything behind it would count as proven.
func TestTheCodeBehindATestForAnErrorIsReached(test *testing.T) {
	test.Parallel()
	expectReported(test, reachedTests)
}

// TestOnlyAnErrorIsThrown verifies that a value is thrown, and given to code that throws it, only
// when it is proven to be an Error.
func TestOnlyAnErrorIsThrown(test *testing.T) {
	test.Parallel()
	expectReported(test, thrownOthers)
	expectAccepted(test, thrownErrors)
}
