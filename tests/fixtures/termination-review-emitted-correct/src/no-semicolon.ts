export function until(list: number[], box: { value: number }): number { let n = 0
  for (let i = 0; i < list.length; i += 1) {
    const other = n
    list.length > 1 && other >= 0
    box.value = i
    n = i
  }
  return n
}
export default { until };
