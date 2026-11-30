<script>
  import {language, messages, formatNumber} from './preferences.js';
  /** @type {{result: import('./api.js').StudentReview}} */
  let {result} = $props();
  let copy = $derived(messages[$language]);
</script>

<div class="result">
  <h2>{copy.results}</h2>
  <div class="score-card"><strong>{formatNumber(result.score,$language)} / {formatNumber(result.max_score,$language)}</strong><span>{formatNumber(Math.round(result.percent),$language)}%</span></div>
  <div class="score-bar" aria-label={formatNumber(Math.round(result.percent),$language)+'%'}><span style={'inline-size:'+Math.min(100,result.percent)+'%'}></span></div>
  {#each result.questions ?? [] as q (q.id)}
    <article class="review">
      <h3 dir="auto">{q.prompt}</h3>
      <p class:good={q.is_correct} class:bad={!q.is_correct}>{q.is_correct?'✓ '+copy.correct: q.chosen_option_id? '✗ '+copy.incorrect : '○ '+copy.unanswered} · {formatNumber(q.points_earned,$language)} / {formatNumber(q.points_possible,$language)}</p>
      <ul>{#each q.options as option (option.id)}
        <li class:chosen={option.id===q.chosen_option_id} class:correct={option.id===q.correct_option_id} dir="auto">{option.text}{#if option.id===q.chosen_option_id} · {copy.yourChoice}{/if}{#if option.id===q.correct_option_id} · {copy.correctAnswer}{/if}</li>
      {/each}</ul>
    </article>
  {/each}
</div>
<style>
  .score-card{display:flex;justify-content:space-between;align-items:center;padding:var(--space-3);border-radius:var(--radius);background:var(--surface-muted,var(--surface));font-size:1.5rem}
  .score-bar{block-size:.75rem;background:var(--surface-muted,var(--surface));border-radius:999px;overflow:hidden;margin-block:var(--space-3)}
  .score-bar span{display:block;block-size:100%;background:var(--success);border-radius:inherit}
  .review{border-block-start:1px solid var(--border);padding-block:var(--space-3)}
  .review ul{padding-inline-start:var(--space-3)}
  .review li.chosen{font-weight:700}.review li.correct,.good{color:var(--success)}.bad{color:var(--error)}
</style>
