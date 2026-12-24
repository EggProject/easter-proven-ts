// The test checks a copy of this file that holds the bytes a marker in double
// braces names. No file of the repository holds bytes that are not valid UTF-8.
export function hasMark(mark: "{{ED A0 80}}"): boolean {
  return mark.length > 0;
}
