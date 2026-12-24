// This file holds bytes that are not valid UTF-8. An editor that saves it as
// UTF-8 replaces them, and then the expected error is missing.
export function hasMark(mark: "í €"): boolean {
  return mark.length > 0;
}
