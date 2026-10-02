<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Find Swift sources in their conventional folders
Verification-ID: req.languageadapters.5bd27b3b579b

Stele SHALL treat `Sources` and `Tests` in the project root as conventional folders for anchors and for the input digest, as it treats `src` and `tests`: anchors of any kind in `Sources`, and only test anchors in `Tests` unless a runner's folder names it. Stele SHALL also treat as a conventional folder, with anchors of any kind, the folder that holds an `.xcodeproj` or `.xcworkspace` bundle in the project root or in one of its direct subfolders. Every anchor scan, every walk of the input digest, and every runner folder SHALL skip folders named `.build`, `.swiftpm`, or `DerivedData`, and the contents of `.xcodeproj` and `.xcworkspace` bundles, wherever they are. A project without these folders SHALL produce the same anchors and input digest as before.

#### Scenario: Find a package's and an app's Swift anchors
Verification-ID: scn.languageadapters.bb823d89d9ac

- **WHEN** a project with the Swift adapter enabled holds `Sources/Cart/Cart.swift` and `Tests/CartTests/CartTests.swift` with anchors, an Xcode app `App/App.xcodeproj` with `App/App/ContentView.swift` and `App/AppTests/AppTests.swift` with anchors, and copies of those files below `.build`, `App/DerivedData`, and `.swiftpm`
- **THEN** the scanner records the anchors of the four source files once each and none from the copies, the input digest covers the four files and none of the copies, and editing a file below `.build` changes neither
