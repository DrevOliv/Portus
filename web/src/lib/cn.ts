// Tiny className joiner — filters falsy values so conditional classes read
// cleanly (cn("base", active && "on")). No dependency needed for this.
export function cn(...parts: Array<string | false | null | undefined>): string {
  return parts.filter(Boolean).join(" ");
}
