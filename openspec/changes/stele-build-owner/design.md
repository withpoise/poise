## Approach
Replace repository-owner references for stele, stele-languages, stele-adapters, stele-ui, stele-editors, stele-cloud and stele-design, including the Go module and linker identity. Preserve @jensvansteen package paths and GitHub Packages URLs. Retain pinned versions and digests.

## Verification Strategy
Exercise both pin validators with their committed pins and a different repository owner. Run the complete repository gates and force a fresh language-release download from the new organization.

## Follow-up
jensvs must review whether the org repository GITHUB_TOKEN can publish and inspect the existing user-owned GitHub Packages. This change deliberately preserves release.yml publishing authentication.
