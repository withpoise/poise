# Your first check

Maya paid €10 for a room shared by three friends. Leo organised the trip. When they divide the bill, who owes €3.34?

The group agreed that the organiser covers the extra cent. You’ll check that rule, break it on purpose, then see exactly who paid too much.

## Install Poise

Use Node.js 24 and npm on macOS or Linux (ARM64 or x64). Start in a new directory. The [v1 preview](https://www.npmjs.com/package/@withpoise/cli) includes its verifier.

```sh
mkdir poise-hotel
cd poise-hotel
npm init -y
npm install -D --save-exact --ignore-scripts @withpoise/cli@next
npx poise doctor
```

Look for **Matching bundled verifier**. Run `npx poise --version` to confirm your installed version. The [chat walkthrough](/guide/chat-outcomes) requires `1.0.0-next.1` and includes instructions for a local archive.

## Run the example

```sh
npx poise init --example anchors
npx poise check --save
npx poise show --rule a7f3 --last
```

Expect **1/1 checks passed**. The rule view brings three files together.

| File | What to look for |
| --- | --- |
| `docs/adr-001.md` | The agreement about the extra cent |
| `src/hotel.mts` | The `splitHotelBill` function |
| `tests/hotel.test.mts` | A test where the payer and organiser are different people |

## Break the rule

Open `src/hotel.mts`. In the last line of the function, replace `guest === organiser` with `guest === payer`. Leave the document and test alone.

```sh
npx poise check --save
```

This time the command should fail. Read the saved assertion even though the check exited with an error.

```sh
npx poise show --rule a7f3 --last
```

| Guest | Agreed share | After the change |
| --- | ---: | ---: |
| Ari | €3.33 | €3.33 |
| Maya, who paid | €3.33 | **€3.34** |
| Leo, who organised | €3.34 | **€3.33** |

Both totals are €10. A test that checked only the total would miss the mistake.

## Repair the split

Restore `guest === organiser` and save. Before running the test, try `npx poise show --rule a7f3 --last`. Poise hides the previous result because the implementation has changed.

```sh
npx poise check --save
npx poise show --rule a7f3 --last
```

You should see a pass again. This example covers one remaining cent. Who pays two remaining cents is still an open question.

[See how rule checks and journeys work together](/concepts/checks-and-journeys) and [where a design fits](/guide/designs).

**Next** · [Run the same check in CI](/guide/ci) or [connect your own rule](/guide/link).
