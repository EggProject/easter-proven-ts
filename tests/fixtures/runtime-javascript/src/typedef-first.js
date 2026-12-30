/** @typedef {{ value: number, next?: Chain }} Chain */
/** @param {Chain} chain @returns {number} */
export function valueOfChain(chain) {
  return chain.value;
}
/** @param {Date} date @returns {number} */
export function timeOf(date) {
  return date.getTime();
}
/** @param {number[]} values @returns {number} */
export function count(values) {
  return values.length;
}
