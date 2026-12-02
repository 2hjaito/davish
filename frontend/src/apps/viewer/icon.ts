// The Viewer's drawn icon. AppIcon loads it on first use, so it stays out of
// the shell's first screen. It is plain markup with no imports: a Svelte
// component here would split the runtime out of the shell's shared chunk,
// which costs the first screen more than the artwork itself.

/** The artwork on AppIcon's 64×64 grid; uid keeps the gradient id unique. */
export const viewerIcon = (uid: string) =>
  `<defs><linearGradient id="${uid}-bg" x1="0" y1="0" x2="0" y2="1">` +
  `<stop offset="0" stop-color="#5fd4ff"/><stop offset="1" stop-color="#6a3df0"/>` +
  `</linearGradient></defs>` +
  `<rect width="64" height="64" fill="url(#${uid}-bg)"/>` +
  `<rect x="17" y="10" width="36" height="28" rx="6" fill="#fff" opacity="0.45" transform="rotate(9 35 24)"/>` +
  `<g transform="rotate(-6 32 34)">` +
  `<rect x="10" y="21" width="40" height="32" rx="6" fill="#2a1580" opacity="0.3"/>` +
  `<rect x="10" y="19" width="40" height="32" rx="6" fill="#fff"/>` +
  `<rect x="14" y="23" width="32" height="24" rx="3" fill="#d9ecff"/>` +
  `<circle cx="38" cy="30" r="3.5" fill="#ffc83d"/>` +
  `<path d="M14 42 24 32l7 8 5-5 10 9a3 3 0 0 1-3 3H17a3 3 0 0 1-3-3Z" fill="#6a3df0"/>` +
  `</g>` +
  `<circle cx="47" cy="47" r="9.5" fill="#1d1050" stroke="#fff" stroke-width="2.5"/>` +
  `<path d="M44.5 42.5v9l7.5-4.5Z" fill="#fff" stroke="#fff" stroke-width="1.5" stroke-linejoin="round"/>`
