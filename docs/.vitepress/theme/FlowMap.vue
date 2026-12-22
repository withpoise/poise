<template>
  <figure class="flow">
    <figcaption>Journey test · Share a hotel bill</figcaption>
    <div class="visit" v-for="(row, i) of steps" :key="row.check">
      <div>
        <span>Step {{ i + 1 }} · {{ row.feature }}</span>
        <strong>{{ row.action }}</strong>
      </div>
      <span class="arrow" aria-hidden="true">→</span>
      <div>
        <span>Rule check · {{ row.check }}</span>
        <strong>{{ row.rule }}</strong>
      </div>
    </div>
    <a href="/guide/designs">Step 2 · Bill details → View the design link</a>
  </figure>
</template>

<script setup>
const steps = [
  {feature: 'Expenses', action: 'Maya splits €10 among three guests.', check: 'extra_cent', rule: 'The organiser covers the extra cent.'},
  {feature: 'Chat', action: 'Leo opens the bill from chat.', check: 'reader', rule: 'Each reader sees their own share.'},
]
</script>

<style scoped>
.flow { margin: 24px 0; border: 1px solid var(--vp-c-divider); border-radius: 14px; background: var(--vp-c-bg-soft); overflow: hidden; }
.flow figcaption { padding: 14px 20px; font-size: 14px; color: var(--vp-c-bg-soft); background: var(--vp-c-text-1); }
.visit { display: grid; grid-template-columns: 1fr 24px 1fr; gap: 16px; padding: 18px 20px; align-items: center; border-bottom: 1px solid var(--vp-c-divider); }
.visit span { display: block; font: 12px/1.5 var(--vp-font-family-mono); color: var(--vp-c-brand-1); margin-bottom: 5px; }
.visit strong { font-size: 16px; font-weight: 500; line-height: 1.4; }
.visit .arrow { font-size: 20px; margin: 0; }
.flow a { display: block; font-size: 14px; padding: 12px 20px; }
@media (max-width: 700px) {
  .visit { grid-template-columns: auto; gap: 4px; }
  .visit .arrow { transform: rotate(90deg); width: fit-content; }
}
</style>
