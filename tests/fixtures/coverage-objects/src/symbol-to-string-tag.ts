import type { NonEmptyString } from "@easter-proven-ts/types";

export function symbolTag(): NonEmptyString {
  return Symbol("a")[Symbol.toStringTag];
}
export function promiseTag(): NonEmptyString {
  return Promise.resolve(1)[Symbol.toStringTag];
}
export function jsonTag(): NonEmptyString {
  return JSON[Symbol.toStringTag];
}
export function mathTag(): NonEmptyString {
  return Math[Symbol.toStringTag];
}
export function bufferTag(): NonEmptyString {
  return new ArrayBuffer(1)[Symbol.toStringTag];
}
export function sharedBufferTag(): NonEmptyString {
  return new SharedArrayBuffer(1)[Symbol.toStringTag];
}
export function atomicsTag(): NonEmptyString {
  return Atomics[Symbol.toStringTag];
}
export function viewTag(): NonEmptyString {
  return new DataView(new ArrayBuffer(1))[Symbol.toStringTag];
}
export function mapTag(): NonEmptyString {
  return new Map()[Symbol.toStringTag];
}
export function setTag(): NonEmptyString {
  return new Set()[Symbol.toStringTag];
}
export function weakMapTag(): NonEmptyString {
  return new WeakMap()[Symbol.toStringTag];
}
export function weakSetTag(): NonEmptyString {
  return new WeakSet()[Symbol.toStringTag];
}
export function weakReferenceTag(): NonEmptyString {
  return new WeakRef({})[Symbol.toStringTag];
}
export function registryTag(): NonEmptyString {
  return new FinalizationRegistry((): void => {})[Symbol.toStringTag];
}
export function bigIntegerTag(): NonEmptyString {
  return BigInt(1)[Symbol.toStringTag];
}
export function typedArrayTag(): NonEmptyString {
  return new Uint8Array(1)[Symbol.toStringTag];
}
export function stackTag(): NonEmptyString {
  return new DisposableStack()[Symbol.toStringTag];
}
export function asyncStackTag(): NonEmptyString {
  return new AsyncDisposableStack()[Symbol.toStringTag];
}
export function iteratorTag(): NonEmptyString {
  return [1].values()[Symbol.toStringTag];
}
