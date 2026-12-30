/** A vendor may send an ID in place of a name, and an ID has no initials. */
export const isVendorId = (name: string) => name.startsWith("ID ");

/**
 * A name's two initials, from its first and last words, such as "MC" for "Megan Carter".
 * A name of one word gives its first two letters.
 */
export function initials(name: string) {
  const words = name.trim().split(/\s+/);
  const [first = "", last] = [words[0], words.length > 1 ? words.at(-1) : undefined];
  const letters = last
    ? [Array.from(first)[0], Array.from(last)[0]]
    : Array.from(first).slice(0, 2);
  return letters.join("").toUpperCase();
}
