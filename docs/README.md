# Poise documentation

Run these commands from the repository root with Node.js 24 and npm. The site has its own lockfile and uses local fonts. No CLI build or private packages are needed.

```sh
npm ci --prefix docs --ignore-scripts
npm run dev --prefix docs
```

For a production check, run `npm run build --prefix docs` followed by `npm run preview --prefix docs`.

VitePress reads `docs/poise/` and uses the navigation and theme in `docs/.vitepress/`. Several pages include code directly from `poise/example/`. Keep the older Stele guides outside the Poise source directory. Check search, narrow screens and the interactive bill example after changing the theme.

GitHub Actions builds the site on changes to the documentation or the examples on `next`. Only the contents of `docs/.vitepress/dist/` go to GitHub Pages at https://docs.withpoise.dev/.
