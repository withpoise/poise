## Decisions

### Reserve stock through row locks

Each basket item locks its stock row before the order is recorded, so two shoppers cannot reserve the last item twice.
This implements `req.checkout.1a2b3c4d5e6f` without inferring a link from the heading.

### Payment outcomes

Each outcome decides what is recorded and what happens to the reserved stock:
| Outcome | Order | Stock |
| :--- | :---: | ---: |
| Authorized | recorded | kept |
| `declined \| expired` | not recorded | released |
| Timed out |

Lines with a pipe | but no delimiter row stay a paragraph.

### Authorize before recording

The card is authorized first; a declined card records nothing.
This implements `req.payment.5e6f7a8b9c0d`.

The renderer treats [external links](https://example.invalid), ![images](https://example.invalid/image.png),
and <span>raw HTML</span> as literal text under restricted Markdown version 2, and renders the table above.
