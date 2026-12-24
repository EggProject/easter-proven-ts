import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function hours(): PositiveOrZeroNumber {
  return Temporal.Duration.from({ hours: 1 }).hours;
}
export function now(): PositiveOrZeroNumber {
  return Temporal.Now.instant().epochMilliseconds;
}
export function instant(): PositiveOrZeroNumber {
  return Temporal.Instant.from("1970-01-01T00:00:00Z").epochMilliseconds;
}
export function day(): PositiveOrZeroNumber {
  return Temporal.PlainDate.from("2026-01-01").day;
}
export function hour(): PositiveOrZeroNumber {
  return Temporal.PlainTime.from("10:00").hour;
}
export function month(): PositiveOrZeroNumber {
  return Temporal.PlainDateTime.from("2026-01-01T10:00").month;
}
export function zoned(): PositiveOrZeroNumber {
  return Temporal.ZonedDateTime.from("2026-01-01T10:00[UTC]").hour;
}
export function yearMonth(): PositiveOrZeroNumber {
  return Temporal.PlainYearMonth.from("2026-01").month;
}
export function monthDay(): PositiveOrZeroNumber {
  return Temporal.PlainMonthDay.from("01-02").day;
}
