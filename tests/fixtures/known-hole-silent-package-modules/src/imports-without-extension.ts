import { Children } from "#react";
export function stored(): number {
  return Children.count(["tea"]);
}
