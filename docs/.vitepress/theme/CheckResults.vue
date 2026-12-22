<script setup>
import { ref } from 'vue'
const selected = ref(0)
const cases = [
  ['Original', 'Leo sees €3.34 and Tom cannot open the bill.'],
  ['Guest access breaks', 'The reader check fails because Tom gets €0 instead of an error. Both journeys still pass because they use guests.'],
  ['Leo sees Maya’s share', 'The sharing journey fails. Leo sees €3.33 instead of €3.34. The reader check still passes because it asks about Maya and Tom.']
]
</script>

<template>
  <div class="results">
    <div class="choices" role="group" aria-label="Compare Trips results">
      <button v-for="([label], i) of cases" :key="label" type="button" :aria-pressed="selected === i" @click="selected = i">{{ label }}</button>
    </div>
    <div aria-live="polite">
      <div class="counts">
        <div :class="{fail:selected === 1}">Rule checks <b>{{ selected === 1 ? '1/2' : '2/2' }} passed</b></div>
        <div :class="{fail:selected === 2}">Journeys <b>{{ selected === 2 ? '1/2' : '2/2' }} passed</b></div>
        <div :class="{fail:selected}">Overall <b>{{ selected ? 'Failed' : 'Passed' }}</b></div>
      </div>
      <p>{{ cases[selected][1] }}</p>
    </div>
  </div>
</template>

<style scoped>
.results { background: var(--vp-c-bg-soft); margin: 20px 0; border: 1px solid var(--vp-c-divider); border-radius: 14px; padding: 16px; }
.choices, .counts { display: flex; flex-wrap: wrap; gap: 6px; }
.choices button { font-size: 14px; border: 1px solid var(--vp-c-divider); border-radius: 22px; padding: 6px 12px; }
.choices button:hover { border-color: var(--vp-c-brand-1); }
.choices button[aria-pressed=true] { color: var(--vp-c-bg-soft); background: var(--vp-c-text-1); }
.counts { margin: 18px 0 10px; }
.counts div { flex: 1; background: #e1ece6; color: #295547; padding: 12px; font-size: 14px; border-radius: 9px; }
.counts .fail { background: #f5e1d7; color: #913820; }
.counts b { display: block; font-weight: 570; font-size: 17px; }
.results p { margin: 0; font-size: 15px; line-height: 1.55; }
@media (max-width: 520px) {
  .counts { flex-direction: column; }
  .counts div { display: flex; justify-content: space-between; align-items: center; padding: 6px 12px; }
}
</style>
