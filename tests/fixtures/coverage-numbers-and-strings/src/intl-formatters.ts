import type { PositiveOrZeroNumber, NonEmptyString } from "@easter-proven-ts/types";

export function dated(): NonEmptyString {
  return new Intl.DateTimeFormat("en").format(new Date(5));
}
export function listed(): NonEmptyString {
  return new Intl.ListFormat("en").format(["tea"]);
}
export function plural(): NonEmptyString {
  return new Intl.PluralRules("en").select(1);
}
export function relative(): NonEmptyString {
  return new Intl.RelativeTimeFormat("en").format(1, "day");
}
export function named(): NonEmptyString {
  return new Intl.DisplayNames("en", { type: "region" }).of("HU") ?? "none";
}
export function lasting(): NonEmptyString {
  return new Intl.DurationFormat("en").format({ hours: 1 });
}
export function locale(): NonEmptyString {
  return new Intl.Locale("en").language;
}
export function canonical(): NonEmptyString {
  return Intl.getCanonicalLocales("en")[0] ?? "none";
}
export function supported(): PositiveOrZeroNumber {
  return Intl.supportedValuesOf("currency").length > 0 ? 1 : -1;
}
export function segmented(): PositiveOrZeroNumber {
  return [...new Intl.Segmenter("en").segment("tea")].length > 0 ? 1 : -1;
}
export function compared(): PositiveOrZeroNumber {
  return new Intl.Collator("en").compare("b", "a");
}
