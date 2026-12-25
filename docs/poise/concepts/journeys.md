# Journeys and screens

A journey follows a person trying to do something. Maya splits a hotel bill, then Leo opens it from the group chat. This crosses two features and touches two rules.

[Compare rule checks with the journey test](/concepts/checks-and-journeys) to see how one can fail while the other passes.

## Explore the Trips example

Start in a fresh directory, separate from the hotel example. Use Node.js 24.

```sh
npm init -y
npm install -D --save-exact --ignore-scripts @withpoise/cli@next
npx poise init --example journeys
npx poise check --save
npx poise show --rule own_share --last
```

Expect **2/2 rule checks passed** and **2/2 journeys passed**. The rule about seeing your own share appears in both journeys. Leo opens a bill from chat and Maya checks a previous bill.

## Read a journey

Open `.poise/journeys/share.json`. Its steps reference check IDs from `.poise/links/trips.json`. The final `test` is the journey’s own executable test.

<<< ../../../poise/example/journeys/.poise/journeys/share.json

Trips reports one verdict for the whole journey. A failed journey alone doesn’t identify which step failed, and a passing journey can’t clear a failed rule.

In `next.1` a step can reference multiple rules directly. [Follow a chat message from rule to evidence](/guide/chat-outcomes) to see which rules a step touches and which outcomes the browser actually verifies.

## Find every visit to a screen

```sh
npx poise screens
npx poise screens --screen bill --platform web --json
npx poise screens --journey share --feature chat --json
```

The Bill details screen appears in both journeys. Each visit connects a step and platform. This example runs Node tests. The web and iOS labels tell you where an interaction belongs. They provide no evidence that a browser or iPhone ran.

## Link another screen

Create a child of Bill details and preview the visit before saving it.

```sh
npx poise screen receipt --name Receipt --parent bill
npx poise screen receipt --platform web --step open_message --cue opened --dry-run
npx poise screen receipt --platform web --step open_message --cue opened
npx poise screens --screen bill
```

Commit `.poise/screens/receipt.json` with the journey. [Link a design to Bill details](/guide/designs) to open the intended screen from the rule. For a browser run with video, follow [Playwright and recordings](/integrations/playwright).
