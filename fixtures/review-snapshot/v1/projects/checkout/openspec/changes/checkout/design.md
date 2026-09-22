## Decisions

### Reserve stock through row locks

Each basket item locks its stock row before the order is recorded, so two shoppers cannot reserve the last item twice.

### Authorize before recording

The card is authorized first; a declined card records nothing.
