<script>
  import {language,messages,formatNumber} from './preferences.js';
  import Card from './lib/ui/Card.svelte';
  let copy=$derived(messages[$language]);
  let steps=$derived([[copy.createQuiz,copy.stepCreate],[copy.showQR,copy.stepQR],[copy.seeResults,copy.stepResults]]);
  let features=$derived([copy.featureTimers,copy.featureShuffle,copy.featureLive,copy.featureResults]);
</script>
<section class="details" aria-labelledby="steps-title">
  <h2 id="steps-title">{copy.howItWorks}</h2>
  <div class="steps">
    {#each steps as step,index}
      <Card><span class="number">{formatNumber(index+1,$language)}</span><h3>{step[0]}</h3><p>{step[1]}</p></Card>
    {/each}
  </div>
  <h2>{copy.features}</h2>
  <div class="features">
    {#each features as feature,index}
      <Card>
        <svg width="32" height="32" viewBox="0 0 32 32" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          {#if index===0}<circle cx="16" cy="17" r="11"/><path d="M16 10v7l5 3M12 3h8"/>
          {:else if index===1}<path d="M4 8h5c7 0 7 16 14 16h5m-4-4 4 4-4 4M4 24h5c7 0 7-16 14-16h5m-4-4 4 4-4 4"/>
          {:else if index===2}<rect x="3" y="5" width="26" height="19" rx="4"/><path d="M11 28h10M8 16l5-5 5 6 6-5"/>
          {:else}<path d="M5 4v23h24M11 21v-7m7 7V9m7 12V4"/>
          {/if}
        </svg>
        <h3>{feature}</h3>
      </Card>
    {/each}
  </div>
</section>
<style>
  .details { max-inline-size: 68rem; margin: var(--space-6) auto; }
  .steps,.features { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(100%, 13rem),1fr)); gap:var(--space-3); }
  h2 { margin-block:var(--space-6) var(--space-3); text-align:center; }
  h3 { margin-block:var(--space-2); font-size:var(--font-base); }
  p { color:var(--muted); margin:0; }
  .number { display:inline-grid; place-items:center; inline-size:2.5rem; block-size:2.5rem; border-radius:var(--radius); background:var(--accent-gradient); color:var(--primary); font-weight:750; }
  svg { color:var(--primary); }
</style>
