<script setup>
import { ref } from 'vue'
const broken = ref(false)
const topics = [
  ['Link a rule', 'Connect a paragraph to a function and a test in your project.', '/guide/link', 'M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.6 1.6 M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.6-1.6'],
  ['Checks and journeys', 'See how a journey can fail even when each rule check passes.', '/concepts/checks-and-journeys', 'M7 5h10a3.5 3.5 0 0 1 0 7H7a3.5 3.5 0 0 0 0 7h10 M14 16l3 3-3 3 M7 5a2 2 0 1 1-4 0 2 2 0 0 1 4 0'],
  ['Run in CI', 'Check the same rules on every push with GitHub Actions.', '/guide/ci', 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0 M7.5 12l3 3 6-6'],
  ['Link a design', 'Connect the screen at a journey step to its intended layout.', '/guide/designs', 'M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z M3 9h18 M10 9v12'],
]
</script>

<template>
  <main class="overview">
    <section class="intro">
      <div class="opening">
        <a class="version" href="https://github.com/withpoise/poise/releases/tag/v1.0.0-next.0">CLI · v1 preview</a>
        <h1>Start with a<br><em>single rule.</em></h1>
        <p>Write what should happen in Markdown. Link it to the code and tests behind it, then use Poise to catch changes that break it.</p>
        <div class="actions">
          <a class="primary" href="/guide/quickstart">Run your first check <span>→</span></a>
          <a href="/reference/cli">CLI reference</a>
        </div>
      </div>
      <figure class="demo" :class="{ broken }">
        <svg class="orbits" aria-hidden="true" viewBox="0 0 620 440" fill="none">
          <g v-for="angle in [-18,18]" :key="angle" :transform="'rotate('+angle+' 310 220)'">
            <ellipse cx="310" cy="220" rx="310" ry="122" stroke="#cbc7bb"/>
            <circle :cx="angle === 18 ? 620 : 0" cy="220" r="5" fill="#5e9c8a"/>
          </g>
        </svg>
        <div class="example">
          <div class="rule">
            <div class="eyebrow"><span>Rule</span><span>adr-001.md</span></div>
            <p>When an equal split leaves one cent, the trip organiser covers it.</p>
          </div>
          <div class="receipt" aria-live="polite">
            <div class="eyebrow"><span>Hotel bill</span><span>€10.00</span></div>
            <div class="person">Ari <b>€3.33</b></div>
            <div class="person">Maya <small>Paid the bill</small><b :class="{ extra: broken }">{{ broken ? '€3.34' : '€3.33' }}</b></div>
            <div class="person">Leo <small>Organiser</small><b :class="{ extra: !broken }">{{ broken ? '€3.33' : '€3.34' }}</b></div>
            <div class="result">
              <strong><i aria-hidden="true">{{ broken ? '×' : '✓' }}</i>{{ broken ? 'Check failed' : 'Check passed' }}</strong>
              <button type="button" @click="broken = !broken">{{ broken ? 'Repair the split' : 'Break the rule' }}</button>
            </div>
          </div>
        </div>
        <figcaption>{{ broken ? 'Maya paid the extra cent. Leo should have.' : 'Example · Split €10 between three guests' }}</figcaption>
      </figure>
    </section>
    <section class="explore" aria-labelledby="topics">
      <h2 id="topics">Explore the docs</h2>
      <div class="topics">
        <a v-for="[title, body, href, icon] in topics" :key="href" :href="href">
          <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="icon" /></svg>
          <h3>{{ title }} <span aria-hidden="true">→</span></h3>
          <p>{{ body }}</p>
        </a>
      </div>
    </section>
  </main>
</template>
