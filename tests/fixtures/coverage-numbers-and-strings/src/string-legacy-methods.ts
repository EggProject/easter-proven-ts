import type { NonEmptyString } from "@easter-proven-ts/types";

export function anchorText(): NonEmptyString {
  return "tea".anchor("a");
}
export function bigText(): NonEmptyString {
  return "tea".big();
}
export function blinkText(): NonEmptyString {
  return "tea".blink();
}
export function boldText(): NonEmptyString {
  return "tea".bold();
}
export function fontcolorText(): NonEmptyString {
  return "tea".fontcolor("red");
}
export function fontsizeText(): NonEmptyString {
  return "tea".fontsize(1);
}
export function fixedText(): NonEmptyString {
  return "tea".fixed();
}
export function italicsText(): NonEmptyString {
  return "tea".italics();
}
export function linkText(): NonEmptyString {
  return "tea".link("a");
}
export function smallText(): NonEmptyString {
  return "tea".small();
}
export function strikeText(): NonEmptyString {
  return "tea".strike();
}
export function subText(): NonEmptyString {
  return "tea".sub();
}
export function supText(): NonEmptyString {
  return "tea".sup();
}
export function substrText(): NonEmptyString {
  return "tea".substr(0, 1);
}
export function trimLeftText(): NonEmptyString {
  return "tea".trimLeft();
}
export function trimRightText(): NonEmptyString {
  return "tea".trimRight();
}
