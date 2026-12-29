/** A count with its noun, such as "1 rule" or "1,204 rules". */
export function countOf(count: number, one: string, many = `${one}s`) {
  return `${count.toLocaleString("en")} ${count === 1 ? one : many}`;
}
