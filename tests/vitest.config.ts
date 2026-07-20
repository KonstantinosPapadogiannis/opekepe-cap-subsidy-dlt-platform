import { defineConfig } from 'vitest/config'
import { fileURLToPath } from 'node:url'

// Absolute, όχι bare, path — έτσι ΚΑΘΕ import 'react'/'react-dom' σε ΟΛΟΚΛΗΡΟ το
// module graph (ακόμα και κώδικας που φορτώνεται από frontends/farmer-portal/src)
// resolve-άρει ΤΟ ΙΔΙΟ αντίγραφο εδώ στο tests/node_modules, αντί να ξαναβρεί ένα
// δεύτερο αντίγραφο περπατώντας προς τα πάνω από τη ΔΙΚΗ ΤΟΥ τοποθεσία. Χωρίς αυτό,
// @testing-library/react (React από tests/node_modules) και ο testαρισμένος κώδικας
// (React από frontends/farmer-portal/node_modules) θα έφερναν ΔΥΟ React instances
// στο ίδιο test → "Invalid hook call" σε οτιδήποτε χρησιμοποιεί hooks.
const r = (p: string) => fileURLToPath(new URL(p, import.meta.url))

export default defineConfig({
  test: {
    environment: 'jsdom',
    setupFiles: [r('./vitest.setup.ts')],
    include: ['unit/frontend/**/*.test.{ts,tsx}', 'regression/**/*.test.{ts,tsx}'],
    // Χωρίς αυτό, deps μέσα σε node_modules (π.χ. το @tanstack/react-query που
    // εσωτερικά κάνει import 'react') φορτώνονται με το ΩΜΟ Node require του
    // Vitest (externalized) αντί μέσα από το resolve pipeline του Vite — και τότε
    // το resolve.alias παρακάτω ΔΕΝ εφαρμόζεται πάνω τους καθόλου. `true` = τα
    // πάντα περνάνε από το Vite (πιο αργό, αποδεκτό tradeoff — βλ. README).
    server: { deps: { inline: true } },
  },
  resolve: {
    alias: {
      react: r('./node_modules/react'),
      'react-dom': r('./node_modules/react-dom'),
      '@tanstack/react-query': r('./node_modules/@tanstack/react-query'),
      // Ίδιο instance-collision ρίσκο με το React: pinned εδώ (tests/package.json)
      // στην ΙΔΙΑ έκδοση με το frontends/farmer-portal/package.json.
      'react-router-dom': r('./node_modules/react-router-dom'),
    },
  },
})
