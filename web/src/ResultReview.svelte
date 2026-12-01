<script>
  import {language, messages, formatNumber} from './preferences.js';
  import Badge from './lib/ui/Badge.svelte';
  /** @type {{result: import('./api.js').StudentReview}} */
  let {result} = $props();
  let copy = $derived(messages[$language]);
  let displayed=$state(0);
  let tone=$derived(result.percent>=80?'success':result.percent>=50?'warning':'error');
  let label=$derived(tone==='success'?copy.scoreHigh:tone==='warning'?copy.scoreMid:copy.scoreLow);
  let hint=$derived(tone==='success'?copy.scoreHighHint:tone==='warning'?copy.scoreMidHint:copy.scoreLowHint);
  $effect(()=>{
    const target=result.percent;
    if(matchMedia('(prefers-reduced-motion: reduce)').matches){displayed=target;return}
    let frame=0;
    const start=performance.now();
    /** @param {number} now */
    function animate(now){
      const progress=Math.min(1,(now-start)/800);
      displayed=target*(1-Math.pow(1-progress,3));
      if(progress<1)frame=requestAnimationFrame(animate);
    }
    frame=requestAnimationFrame(animate);
    return()=>cancelAnimationFrame(frame);
  });
</script>

<div class="result">
  <h2>{copy.results}</h2>
  <div class="score-card" style:--score-color={'var(--'+tone+')'} style:--score-bg={'var(--'+tone+'-soft)'}>
    <div class="score-ring" aria-label={formatNumber(Math.round(result.percent),$language)+'%'}>
      <svg viewBox="0 0 120 120" aria-hidden="true"><circle class="track" cx="60" cy="60" r="53"/><circle class="arc" cx="60" cy="60" r="53" pathLength="100" stroke-dasharray="100" stroke-dashoffset={100-Math.min(100,Math.max(0,displayed))}/></svg>
      <div aria-hidden="true"><strong>{formatNumber(Math.round(displayed),$language)}%</strong><span>{formatNumber(result.score,$language)} / {formatNumber(result.max_score,$language)}</span></div>
      {#if tone==='success'}<svg class="sparkles" viewBox="0 0 120 120" aria-hidden="true"><path d="M12 12v8m-4-4h8M108 15v12m-6-6h12M109 98v8m-4-4h8M13 99v12m-6-6h12" stroke="currentColor" stroke-width="2" stroke-linecap="round"/></svg>{/if}
    </div>
    <h3>{tone==='success'?'✓':tone==='warning'?'★':'↗'} {label}</h3><p>{hint}</p>
  </div>
  {#each result.questions ?? [] as q (q.id)}
    <article class="review">
      <h3 dir="auto">{q.prompt}</h3>
      <div class="review-meta"><Badge tone={q.is_correct?'success':q.chosen_option_id?'error':''}>{q.is_correct?'✓ '+copy.correct: q.chosen_option_id? '✗ '+copy.incorrect : '○ '+copy.unanswered}</Badge><span>{formatNumber(q.points_earned,$language)} / {formatNumber(q.points_possible,$language)} {copy.points}</span></div>
      <ul>{#each q.options as option (option.id)}
        <li class:chosen={option.id===q.chosen_option_id} class:correct={option.id===q.correct_option_id}><span dir="auto">{option.text}</span><div class="review-meta">{#if option.id===q.chosen_option_id}<Badge tone={q.is_correct?'success':'error'}>{q.is_correct?'✓':'✗'} {copy.yourChoice}</Badge>{/if}{#if option.id===q.correct_option_id}<Badge tone="success">✓ {copy.correctAnswer}</Badge>{/if}</div></li>
      {/each}</ul>
    </article>
  {/each}
</div>
<style>
  .result{overflow-wrap:anywhere}
  .score-card{text-align:center;padding:var(--space-4);border-radius:var(--radius-lg);background:var(--score-bg);color:var(--score-color);margin-block-end:var(--space-4)}
  .score-ring{position:relative;display:grid;place-items:center;inline-size:min(100%,13rem);aspect-ratio:1;margin-inline:auto}
  .score-ring svg{position:absolute;inset:0;width:100%;height:100%;transform:rotate(-90deg)}
  .score-ring circle{fill:none;stroke-width:7}
  .track{stroke:var(--surface)}
  .arc{stroke:currentColor;stroke-linecap:round}
  .score-ring strong,.score-ring span{display:block;font-variant-numeric:tabular-nums}
  .score-ring strong{font-size:clamp(1.5rem,7vw,2.75rem)}
  .score-ring .sparkles{transform:none;animation:sparkle 900ms var(--easing) both}
  @keyframes sparkle{0%{opacity:0;scale:.8}50%{opacity:1}100%{opacity:0;scale:1.1}}
  @media(prefers-reduced-motion:reduce){.sparkles{display:none}}
  .score-card h3{margin-block:var(--space-2)}
  .score-card p{margin:0}
  .review{border:1px solid var(--border);border-radius:var(--radius-lg);padding:var(--space-3);margin-block:var(--space-3);background:var(--surface)}
  .review h3{margin-block:0 var(--space-2)}
  .review-meta{display:flex;align-items:center;flex-wrap:wrap;gap:var(--space-1);font-size:var(--font-sm)}
  .review ul{list-style:none;padding:0;display:grid;gap:var(--space-2)}
  .review li{display:grid;gap:var(--space-1);padding:var(--space-2);border-radius:var(--radius-sm);border:1px solid var(--border)}
  .review li.chosen{border-color:var(--error);background:var(--error-soft)}
  .review li.correct{border-color:var(--success);background:var(--success-soft);color:var(--success)}
</style>
