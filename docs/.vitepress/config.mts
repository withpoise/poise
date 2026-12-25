import { defineConfig } from "vitepress";

const repo = "https://github.com/withpoise/poise";

export default defineConfig({
  srcDir: "poise",
  lang: "en-GB",
  title: "Poise Docs",
  description: "Link a rule in Markdown to code, tests and journeys with the Poise CLI.",
  cleanUrls: true,
  appearance: false,
  sitemap: { hostname: "https://docs.withpoise.dev" },
  head: [
    ["link", { rel: "icon", type: "image/svg+xml", href: "/favicon.svg" }],
    ["meta", { name: "theme-color", content: "#F1EFE9" }],
  ],
  themeConfig: {
    logo: "/poise.svg",
    siteTitle: 'poise <span class="docs-label">Docs</span>',
    search: { provider: "local" },
    nav: [
      { text: "Guides", link: "/guide/quickstart", activeMatch: "^/guide/" },
      { text: "Concepts", link: "/concepts/checks-and-journeys", activeMatch: "^/concepts/" },
      { text: "CLI reference", link: "/reference/cli", activeMatch: "^/reference/" },
      { text: "Poise", link: "https://withpoise.dev/" },
    ],
    sidebar: [
      { text: "Get started", items: [
        { text: "Your first check", link: "/guide/quickstart" },
        { text: "Link an existing project", link: "/guide/link" },
        { text: "Chat journey walkthrough", link: "/guide/chat-outcomes" },
        { text: "Link a design", link: "/guide/designs" },
        { text: "Run in CI", link: "/guide/ci" },
      ] },
      { text: "Concepts", items: [
        { text: "Rule checks and journeys", link: "/concepts/checks-and-journeys" },
        { text: "Rules and evidence", link: "/concepts/rules" },
        { text: "Journeys and screens", link: "/concepts/journeys" },
      ] },
      { text: "Integrations", items: [
        { text: "Node and Vitest", link: "/integrations/tests" },
        { text: "Playwright and recordings", link: "/integrations/playwright" },
        { text: "Working with agents", link: "/integrations/agents" },
      ] },
      { text: "Reference", items: [
        { text: "CLI commands", link: "/reference/cli" },
        { text: "Project files", link: "/reference/files" },
        { text: "Troubleshooting", link: "/reference/troubleshooting" },
      ] },
    ],
    socialLinks: [{ icon: "github", link: repo + "/tree/next" }],
    editLink: {
      pattern: repo + "/edit/next/docs/poise/:path",
      text: "Edit this page on GitHub",
    },
    footer: {
      message: '<a href="https://withpoise.dev">Poise</a> &nbsp; / &nbsp; <a href="https://www.npmjs.com/package/@withpoise/cli">npm</a> &nbsp; / &nbsp; <a href="https://github.com/withpoise/poise/releases">Release notes</a>',
    },
    outline: { level: [2, 3], label: "On this page" },
  },
});
