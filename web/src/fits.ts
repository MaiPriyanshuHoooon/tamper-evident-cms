/** Every word must stand in the text, in any order and case. */
export const fits = (text: string, words: string) => words.trim().toLowerCase().split(/\s+/).every((w) => text.toLowerCase().includes(w));
