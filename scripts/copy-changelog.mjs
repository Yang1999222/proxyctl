import { copyFileSync, mkdirSync } from 'node:fs';

const publicDir = new URL('../ui/desktop/public/', import.meta.url);
mkdirSync(publicDir, { recursive: true });
copyFileSync(new URL('../docs/UI-CHANGELOG.md', import.meta.url), new URL('changelog.md', publicDir));
