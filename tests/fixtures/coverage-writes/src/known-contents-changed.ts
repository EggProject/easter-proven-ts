import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function readOnly(): PositiveOrZeroNumber {
  const parts = "b,a".split(",");
  const copy = [parts[0]];
  const { first } = { first: parts[1] };
  return parts[0] === "b" && copy.length === 1 && first === "a" ? 1 : -1;
}
export function readByACallback(): PositiveOrZeroNumber {
  const parts = ["b", "a"];
  const texts = ["q"].map((text: string): string => text.trim());
  return parts[0] === "b" && texts.length === 1 ? 1 : -1;
}
export function readByReduce(): PositiveOrZeroNumber {
  const parts = ["b", "a"];
  ["q"].reduce(
    (count: number, text: string, index: number): number => count + index,
    0,
  );
  return parts[0] === "b" ? 1 : -1;
}
export function arrayPatternWrong(): PositiveOrZeroNumber {
  const parts = "b,a".split(",");
  [parts[0], parts[1]] = ["a", "b"];
  return parts[0] === "b" ? 1 : -1;
}
export function objectPatternWrong(): PositiveOrZeroNumber {
  const parts = "b,a".split(",");
  ({ first: parts[0] } = { first: "a" });
  return parts[0] === "b" ? 1 : -1;
}
export function nestedPatternWrong(): PositiveOrZeroNumber {
  const parts = "b,a".split(",");
  [[parts[0]]] = [["q"]];
  return parts[0] === "b" ? 1 : -1;
}
export function restPatternWrong(): PositiveOrZeroNumber {
  const parts = "b,a".split(",");
  [...[parts[0]]] = ["q"];
  return parts[0] === "b" ? 1 : -1;
}
export function defaultInAPatternWrong(): PositiveOrZeroNumber {
  const parts = ["b", "a"];
  [parts[0] = "z"] = [] as string[];
  return parts[0] === "b" ? 1 : -1;
}
export function loopTargetWrong(): PositiveOrZeroNumber {
  const parts = "b,a".split(",");
  for (parts[0] of ["x", "y"]) {
  }
  return parts[0] === "b" ? 1 : -1;
}
export function patternAsLoopTargetWrong(): PositiveOrZeroNumber {
  const parts = "b,a".split(",");
  for ([parts[0]] of [["q"]]) {
  }
  return parts[0] === "b" ? 1 : -1;
}
export function targetOfForInWrong(): PositiveOrZeroNumber {
  const parts = "b,a".split(",");
  for (parts[0] in { q: 1 }) {
  }
  return parts[0] === "b" ? 1 : -1;
}
export function targetOfALoopWithBreakWrong(): PositiveOrZeroNumber {
  const parts = ["b", "a"];
  for (parts[0] of ["x", "y"]) {
    break;
  }
  return parts[0] === "b" ? 1 : -1;
}
export function methodByNameWrong(): PositiveOrZeroNumber {
  const parts = "b,a".split(",");
  parts["unshift"]("q");
  return parts[0] === "b" ? 1 : -1;
}
export function methodInParenthesesWrong(): PositiveOrZeroNumber {
  const parts = ["b", "a"];
  parts.unshift("q");
  return parts[0] === "b" ? 1 : -1;
}
export function methodWithAnAssertionWrong(): PositiveOrZeroNumber {
  const parts = ["b", "a"];
  parts.unshift!("q");
  return parts[0] === "b" ? 1 : -1;
}
export function assertedElementWrong(): PositiveOrZeroNumber {
  const parts = "b,a".split(",");
  (parts[0] as string) = "x";
  return parts[0] === "b" ? 1 : -1;
}
export function nonNullElementWrong(): PositiveOrZeroNumber {
  const parts = ["b", "a"];
  parts[0]! = "x";
  return parts[0] === "b" ? 1 : -1;
}
export function callbackOfMapWrong(): PositiveOrZeroNumber {
  const parts = "b,a".split(",");
  ["q"].map((text: string): string => (parts[0] = text));
  return parts[0] === "b" ? 1 : -1;
}
export function callInACallbackWrong(): PositiveOrZeroNumber {
  const parts = "b,a".split(",");
  ["q"].map((text: string): number => parts.unshift(text));
  return parts[0] === "b" ? 1 : -1;
}
export function restOfACallbackWrong(): PositiveOrZeroNumber {
  const parts = ["b", "a"];
  parts.map((...all: [string, number, string[]]): string => (all[2][0] = "q"));
  return parts[0] === "b" ? 1 : -1;
}
export function argumentsOfACallbackWrong(): PositiveOrZeroNumber {
  const parts = ["b", "a"];
  parts.map(function (part: string): string {
    arguments[2][0] = "q";
    return part;
  });
  return parts[0] === "b" ? 1 : -1;
}
export function arrayOfReduceWrong(): PositiveOrZeroNumber {
  const parts = ["b", "a"];
  parts.reduce(
    (low: string, part: string, index: number, all: string[]): string => {
      all[0] = "q";
      return low;
    },
    "",
  );
  return parts[0] === "b" ? 1 : -1;
}
export function resultOfMapWrong(): PositiveOrZeroNumber {
  const prices = [1].map((price: number): number => price);
  [prices[0]] = [-1];
  return prices[0] === 1 ? 1 : -1;
}
export function fieldWrong(): PositiveOrZeroNumber {
  const item = { name: "b" };
  [item.name] = ["a"];
  return item.name === "b" ? 1 : -1;
}
export function fieldAsLoopTargetWrong(): PositiveOrZeroNumber {
  const item = { name: "b" };
  for (item.name of ["a"]) {
  }
  return item.name === "b" ? 1 : -1;
}
export function testedPartWrong(text: string): PositiveOrZeroNumber {
  const parts = text.split(",");
  if (parts[0] !== "x") {
    return 1;
  }
  [parts[0]] = ["a"];
  return parts[0] === "x" ? 1 : -1;
}
