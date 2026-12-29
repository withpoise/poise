// Package assets supplies offline templates to the native CLI.
package assets

import "embed"

// Files contains only the explicitly released examples and adapter resources.
//
//go:embed recipes/vite-coverage.mjs
//go:embed recipes/playwright-coverage.mjs
//go:embed adapters/cypress.mjs
//go:embed adapters/xcuitest.mjs
//go:embed adapters/custom.mjs
//go:embed ADAPTERS.md
//go:embed recipes/android.mjs
//go:embed recipes/e2e.mjs
//go:embed schema/adapter-result.schema.json
//go:embed example/chat/.poise/config.json
//go:embed example/chat/.poise/journeys/read_history.json
//go:embed example/chat/.poise/links/chat.json
//go:embed example/chat/.poise/screens/thread.json
//go:embed example/chat/README.md
//go:embed example/chat/docs/chat.md
//go:embed example/chat/e2e/chat.spec.mjs
//go:embed example/chat/playwright.config.mjs
//go:embed example/chat/src/chat.mjs
//go:embed example/chat/tests/rules.test.mjs
//go:embed example/hotel/.poise/config.json
//go:embed example/hotel/.poise/links/hotel.json
//go:embed example/hotel/docs/adr-001.md
//go:embed example/hotel/docs/background.md
//go:embed example/hotel/src/hotel.mts
//go:embed example/hotel/tests/hotel.test.mts
//go:embed example/anchors/.poise/config.json
//go:embed example/anchors/.poise/links/hotel.json
//go:embed example/anchors/docs/adr-001.md
//go:embed example/anchors/docs/background.md
//go:embed example/anchors/docs/policy.md
//go:embed example/anchors/src/hotel.mts
//go:embed example/anchors/tests/hotel.test.mts
//go:embed example/journeys/.poise/config.json
//go:embed example/journeys/.poise/journeys/history.json
//go:embed example/journeys/.poise/journeys/share.json
//go:embed example/journeys/.poise/links/trips.json
//go:embed example/journeys/.poise/screens/bill.json
//go:embed example/journeys/.poise/screens/conversation.json
//go:embed example/journeys/.poise/screens/trip.json
//go:embed example/journeys/docs/trips.md
//go:embed example/journeys/src/trips.mjs
//go:embed example/journeys/tests/trips.test.mjs
var Files embed.FS
