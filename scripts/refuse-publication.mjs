console.error(
  "Public registry publication is disabled while the Stele core is private. Use npm pack and a private GitHub release.",
);
process.exitCode = 1;
