<script>
  import Skeleton from './lib/ui/Skeleton.svelte';
  import EmptyState from './lib/ui/EmptyState.svelte';
  import {onMount} from 'svelte';
  import {api, errorCode} from './api.js';
  import {language, messages, formatNumber} from './preferences.js';
  import ErrorMessage from './ErrorMessage.svelte';

  /** @type {{quizId: string, examId: string}} */
  let {quizId, examId} = $props();
  let copy = $derived(messages[$language]);
  let page = $derived('/quizzes/' + quizId + '/exams/' + examId);
  let endpoint = $derived('/teacher/exams/' + examId);
  /** @typedef {{id: number, first_name: string, last_name: string, student_id: string | null, status: 'not_started'|'in_progress'|'submitted'|'did_not_start', answered_count: number, score: number|null, max_score: number|null, submitted_at: string|null}} Participant */
  /** @typedef {{average:number, median:number,min:number,max:number}} Stats */
  /** @typedef {{counts: Record<string,number>, score:Stats, percent:Stats, distribution:number[], questions:{question_id:number,text:string,correct_percent:number,unanswered_percent:number,options:{index:number,text:string,count:number}[]}[]}} Analytics */
  /** @type {import('./api.js').Exam | undefined} */
  let exam = $state();
  /** @type {Participant[]} */
  let participants = $state([]);
  /** @type {Analytics | undefined} */
  let analytics = $state();
  let questionCount = $state(0);
  let instant = $state(false);
  let connected = $state(false);
  let pending = $state(false);
  let error = $state('');
  let analyticsError = $state('');
  let tab = $state('live');
  let search = $state('');
  let sortKey = $state('name');
  let descending = $state(false);
  let clock = $state(performance.now());
  let deadline = $state(0);
  let version = 0;
  let alive = true;
  let analyticsBusy = false;
  let analyticsDirty = false;
  let polling = false;
  /** @type {ReturnType<typeof setTimeout> | undefined} */
  let analyticsTimer;
  const statuses = /** @type {const} */ (['not_started', 'in_progress', 'submitted', 'did_not_start']);
  const tabs = /** @type {const} */ (['live', 'resultsTab', 'analyticsTab']);
  const columns = /** @type {const} */ (['name', 'studentId', 'status', 'score', 'percent', 'submittedTime']);
  const metrics = /** @type {const} */ (['average', 'median', 'max', 'min']);
  let counts = $derived(Object.fromEntries(statuses.map(status => [status, participants.filter(p => p.status === status).length])));
  let countdown = $derived(Math.max(0, Math.ceil((deadline - clock)/1000)));
  let filtered = $derived(participants.filter(p => (name(p) + ' ' + (p.student_id ?? '')).toLocaleLowerCase().includes(search.trim().toLocaleLowerCase())));
  let sorted = $derived([...filtered].sort((left,right) => {
    const a = sortValue(left), b = sortValue(right);
    if (a === null) return b === null ? 0 : 1;
    if (b === null) return -1;
    const order = typeof a === 'number' && typeof b === 'number' ? a-b : String(a).localeCompare(String(b),$language,{numeric:true});
    return descending ? -order : order;
  }));
  let finalized = $derived(analytics ? Object.values(analytics.counts).reduce((sum,count) => sum+count,0) : 0);
  let histogramMax = $derived(Math.max(1,...(analytics?.distribution ?? [])));

  /** @param {Participant} p */
  function name(p) { return p.first_name + ' ' + p.last_name; }
  /** @param {Participant} p */
  function percent(p) { return p.score === null || p.max_score === null ? null : p.max_score > 0 ? p.score / p.max_score * 100 : 0; }
  /** @param {number|null} value */
  function number(value) { return value === null ? '—' : formatNumber(Math.round(value*100)/100,$language); }
  /** @param {number|null} value */
  function percentage(value) { return value === null ? '—' : new Intl.NumberFormat($language === 'fa' ? 'fa-IR-u-nu-arabext' : 'en-u-nu-latn',{style:'percent',maximumFractionDigits:1}).format(value/100); }
  /** @param {string|null} value */
  function date(value) { return value ? new Intl.DateTimeFormat($language === 'fa' ? 'fa-IR-u-ca-persian-nu-arabext' : 'en-u-ca-gregory-nu-latn',{dateStyle:'medium',timeStyle:'short'}).format(new Date(value)) : '—'; }
  /** @param {Participant} p */
  function sortValue(p) {
    switch(sortKey) { case 'studentId': return p.student_id; case 'status': return copy.statuses[p.status]; case 'score': return p.score; case 'percent': return percent(p); case 'submittedTime': return p.submitted_at ? Date.parse(p.submitted_at) : null; default: return name(p); }
  }
  /** @param {string} key */
  function sort(key) { if(sortKey === key) descending = !descending; else { sortKey = key; descending = false; } }
  /** @param {import('./api.js').Exam} row */
  function updateExam(row) {
    exam = row;
    clock = performance.now();
    const end = Date.parse(row.entry_ends_at) + (row.phase === 'open' ? 0 : row.duration_sec*1000);
    deadline = clock + end - Date.parse(row.server_time);
  }
  /** @param {{exam: import('./api.js').Exam, participants:Participant[]}} snapshot */
  function applySnapshot(snapshot) { updateExam(snapshot.exam); participants = snapshot.participants; }
  async function refresh() {
    if (polling) return;
    polling = true;
    const current = version;
    try {
      const snapshot = await api(endpoint+'/snapshot');
      if (alive && current === version) { applySnapshot(snapshot); error = ''; }
    } catch(failure) { if(alive && current === version) error = errorCode(failure); }
    finally { polling = false; }
  }
  async function refreshAnalytics() {
    if(analyticsBusy) { analyticsDirty = true; return; }
    analyticsBusy = true;
    try { const data = await api(endpoint+'/analytics'); if(alive) { analytics = data; analyticsError = ''; } }
    catch(failure) { if(alive) analyticsError = errorCode(failure); }
    finally { analyticsBusy = false; if(analyticsDirty && alive) { analyticsDirty = false; scheduleAnalytics(); } }
  }
  function scheduleAnalytics() { if(tab !== 'analyticsTab' || analyticsTimer !== undefined) return; analyticsTimer = setTimeout(() => { analyticsTimer = undefined; void refreshAnalytics(); },250); }
  /** @param {string} selected */
  function selectTab(selected) { tab = selected; search = ''; if(selected === 'analyticsTab') void refreshAnalytics(); }
  /** @param {string} path @param {string} confirmation @param {string} [method] @param {string} [redirect] */
  async function action(path,confirmation,method='POST',redirect='') {
    if(pending || !confirm(confirmation)) return;
    pending = true; error = '';
    try { await api(path,method); if(redirect) location.assign(redirect); else { await refresh(); scheduleAnalytics(); } }
    catch(failure) { error = errorCode(failure); }
    finally { pending = false; }
  }
  onMount(() => {
    void refresh();
    void api('/quizzes/'+quizId).then(data => { if(alive) questionCount = data.questions.length; }).catch(failure => { if(alive) error = errorCode(failure); });
    void api('/owner').then(data => { if(alive) instant = data.kind === 'instant'; }).catch(() => {});
    const source = typeof EventSource === 'undefined' ? null : new EventSource('/api'+endpoint+'/events');
    if(source) {
      source.onerror = () => { connected = false; };
      source.addEventListener('snapshot', event => { version++; applySnapshot(JSON.parse(event.data)); connected = true; error = ''; scheduleAnalytics(); });
      for(const kind of ['participant_joined','participant_started','participant_finalized','participant_progress','participant_removed']) {
        source.addEventListener(kind,event => {
          version++;
          const data = JSON.parse(event.data);
          if(kind === 'participant_removed') participants = participants.filter(p => p.id !== data.id);
          else if(participants.some(p => p.id === data.id)) participants = participants.map(p => p.id === data.id ? {...p,...data} : p);
          else if(kind !== 'participant_progress') participants = [...participants,data];
          if(kind === 'participant_finalized' || kind === 'participant_removed') scheduleAnalytics();
        });
      }
      source.addEventListener('phase_changed',event => { version++; updateExam(JSON.parse(event.data)); scheduleAnalytics(); });
    }
    const ticker = setInterval(() => { clock = performance.now(); },250);
    const fallback = setInterval(() => { if(!connected) { void refresh(); scheduleAnalytics(); } },5000);
    return () => { alive = false; source?.close(); clearInterval(ticker); clearInterval(fallback); clearTimeout(analyticsTimer); };
  });
</script>

<a href={'/quizzes/'+quizId}>{copy.backToQuiz}</a>
<ErrorMessage code={error} />
{#if exam}
  <section class="panel exam-header">
    <div class="row heading"><div class="grow"><p class="muted">{copy.examManagement}</p><h1 dir="auto">{exam.title}</h1><p>{copy.joinCode}: <bdi dir="ltr">{exam.join_code}</bdi> · {date(exam.starts_at)}</p></div><span class="connection" class:online={connected}>{connected ? copy.liveConnected : copy.liveReconnecting}</span></div>
    <div class="phase"><strong>{copy.phases[/** @type {keyof typeof copy.phases} */ (exam.phase)]}</strong>{#if exam.phase === 'open' || exam.phase === 'in_progress'}<span>{exam.phase === 'open' ? copy.timeToJoin : copy.timeToResults}: <bdi>{number(Math.floor(countdown/60))}:{new Intl.NumberFormat($language === 'fa' ? 'fa-IR-u-nu-arabext' : 'en-u-nu-latn',{minimumIntegerDigits:2}).format(countdown%60)}</bdi></span>{/if}</div>
    <div class="row controls"><a class="projector-link" href={page+'/projector'} target="_blank" rel="noopener">{copy.openProjector}</a><button disabled={pending || exam.phase !== 'open'} onclick={() => action(page+'/close',copy.confirmClose)}>{copy.closeEntry}</button><button disabled={pending || exam.phase === 'results_released'} onclick={() => action(page+'/release',copy.confirmRelease)}>{copy.releaseResults}</button></div>
  </section>
  <nav class="tabs" aria-label={copy.examManagement}>
    {#each tabs as item}<button class:active={tab === item} aria-pressed={tab === item} onclick={() => selectTab(item)}>{copy[item]}</button>{/each}
  </nav>
  {#if tab === 'live'}
    <section class="panel content">
      <div class="stat-grid">
        <div class="stat"><span>{copy.totalParticipants}</span><strong>{number(participants.length)}</strong></div>
        {#each statuses as status}<div class="stat"><span>{copy.statuses[status]}</span><strong>{number(counts[status])}</strong></div>{/each}
      </div>
      <label class="search">{copy.searchParticipants}<input type="search" bind:value={search} placeholder={copy.searchPlaceholder}/></label>
      {#each filtered as participant (participant.id)}
        <div class="participant"><div class="grow"><strong dir="auto">{name(participant)}</strong>{#if participant.student_id}<div class="muted"><bdi>{participant.student_id}</bdi></div>{/if}<span class={'badge '+participant.status}>{copy.statuses[participant.status]}</span>{#if participant.status === 'in_progress'}<span class="progress-text">{copy.answeredOf.replace('{x}',number(participant.answered_count)).replace('{y}',number(questionCount))}</span>{/if}</div>
          {#if exam.phase !== 'results_released' && (participant.status === 'not_started' || participant.status === 'in_progress')}<button class="danger" disabled={pending} onclick={() => action(endpoint+'/participants/'+participant.id+'/remove',copy.confirmFree.replace('{name}',name(participant)))}>{copy.freeParticipant}</button>{/if}
        </div>
      {:else}<p class="empty">{search ? copy.noMatches : copy.noParticipants}</p>{/each}
    </section>
  {:else if tab === 'resultsTab'}
    <section class="panel content">
      <div class="row"><label class="grow search">{copy.searchParticipants}<input type="search" bind:value={search} placeholder={copy.searchPlaceholder}/></label><a class="projector-link" href={'/api'+endpoint+'/export.csv'} download>{copy.exportCSV}</a></div>
      <div class="table-scroll" role="region" aria-label={copy.resultsTab}><table><thead><tr>{#each columns as column}<th aria-sort={sortKey === column ? descending ? 'descending' : 'ascending' : 'none'}><button onclick={() => sort(column)}>{copy[column]}{sortKey === column ? descending ? ' ↓' : ' ↑' : ''}</button></th>{/each}</tr></thead><tbody>
        {#each sorted as participant (participant.id)}<tr><td dir="auto">{name(participant)}</td><td><bdi>{participant.student_id ?? '—'}</bdi></td><td><span class={'badge '+participant.status}>{copy.statuses[participant.status]}</span></td><td>{number(participant.score)}{#if participant.max_score !== null} / {number(participant.max_score)}{/if}</td><td>{percentage(percent(participant))}</td><td>{date(participant.submitted_at)}</td></tr>{/each}
      </tbody></table></div>
      {#if !filtered.length}<p class="empty">{search ? copy.noMatches : copy.noParticipants}</p>{/if}
    </section>
  {:else}
    <section class="panel content">
      <ErrorMessage code={analyticsError} />
      {#if analytics && finalized}
        <p class="muted">{copy.finalizedAttempts}: {number(finalized)}</p>
        <div class="stat-grid">{#each metrics as metric}<div class="stat"><span>{copy.metrics[metric]}</span><strong>{number(analytics.score[metric])}</strong><span>{percentage(analytics.percent[metric])}</span></div>{/each}</div>
        <h2>{copy.distribution}</h2>
        <div class="histogram" role="group" aria-label={copy.distribution}>{#each analytics.distribution as count,index}<div class="bucket"><strong>{number(count)}</strong><div class="bar-track"><div class="bar" style:height={(count/histogramMax*100)+'%'}></div></div><span>{number(index*10)}–{number((index+1)*10)}</span></div>{/each}</div>
        <h2>{copy.questionAnalysis}</h2>
        {#each analytics.questions as question,index (question.question_id)}<details><summary><span dir="auto">{number(index+1)}. {question.text}</span><strong>{percentage(question.correct_percent)} {copy.correct}</strong><div class="question-track"><div style:width={question.correct_percent+'%'}></div></div></summary><div class="breakdown"><p>{copy.unanswered}: {percentage(question.unanswered_percent)}</p>{#each question.options as option}<div class="option-row"><span dir="auto">{option.text}</span><strong>{number(option.count)} · {percentage(option.count/finalized*100)}</strong></div><div class="question-track option-track"><div style:width={(option.count/finalized*100)+'%'}></div></div>{/each}</div></details>{/each}
      {:else if analytics}<EmptyState title={copy.noAnalytics}/>{:else if !analyticsError}<Skeleton label={copy.waiting}/>{/if}
    </section>
  {/if}
  <div class="row danger-zone"><button class="danger" disabled={pending} onclick={() => action(endpoint,copy.confirmDeleteExam,'DELETE','/quizzes/'+quizId)}>{copy.deleteExam}</button>{#if instant}<button class="danger" disabled={pending} onclick={() => action('/auth/instant/exit',copy.confirmClear,'POST','/')}>{copy.exit}</button>{/if}</div>
{:else if !error}<Skeleton label={copy.waiting}/>{:else}<button onclick={refresh}>{copy.refresh}</button>{/if}

<style>
  .exam-header, .content { margin-block: var(--space-3); min-inline-size: 0; }
  .heading { align-items: start; }
  .heading p { margin-block: 0 var(--space-1); }
  h1 { overflow-wrap: anywhere; }
  .connection { align-self: start; padding: var(--space-1) var(--space-2); border-radius: var(--radius); background: var(--warning-soft); color: var(--warning); font-size: .85rem; }
  .connection.online { color: var(--success); background: var(--success-soft); }
  .phase { display: flex; gap: var(--space-3); flex-wrap: wrap; margin-block: var(--space-3); }
  .controls { align-items: center; }
  .projector-link { display: inline-flex; align-items: center; justify-content: center; min-block-size: 2.75rem; padding: var(--space-1) var(--space-3); color: var(--on-primary); background: var(--primary); border-radius: var(--radius); font-weight: 650; text-decoration: none; }
  .tabs { display: flex; gap: var(--space-2); border-block-end: 1px solid var(--border); }
  .tabs button { border: 0; border-radius: var(--radius) var(--radius) 0 0; background: transparent; color: var(--muted); padding-inline: var(--space-4); }
  .tabs button.active { color: var(--primary); border-block-end: 3px solid var(--primary); background: var(--primary-soft); }
  .stat-grid { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(8rem,100%),1fr)); gap: var(--space-2); margin-block-end: var(--space-4); }
  .stat { display: grid; gap: var(--space-1); background: var(--bg); border: 1px solid var(--border); border-radius: var(--radius); padding: var(--space-3); }
  .stat span { color: var(--muted); font-size: .9rem; }
  .stat strong { font-size: 1.7rem; }
  .search { margin-block-end: var(--space-2); }
  .row .search { margin-block-end: 0; }
  .participant { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: var(--space-2); padding-block: var(--space-3); border-block-end: 1px solid var(--border); overflow-wrap: anywhere; }
  .participant strong { display: block; }
  .badge { display: inline-block; border-radius: var(--radius); padding: .15rem var(--space-2); background: var(--bg); color: var(--muted); font-size: .85rem; }
  .badge.in_progress { color: var(--primary); background: var(--primary-soft); }
  .badge.submitted { color: var(--success); background: var(--success-soft); }
  .badge.did_not_start { color: var(--warning); background: var(--warning-soft); }
  .progress-text { margin-inline-start: var(--space-2); font-size: .9rem; }
  .danger { color: var(--error); border-color: var(--error); }
  .danger-zone { margin-block: var(--space-4); }
  .empty { text-align: center; color: var(--muted); padding-block: var(--space-5); }
  .table-scroll { overflow-x: auto; margin-block-start: var(--space-3); max-inline-size: 100%; }
  table { border-collapse: collapse; inline-size: 100%; text-align: start; white-space: nowrap; }
  th,td { padding: var(--space-2); text-align: start; border-block-end: 1px solid var(--border); }
  th button { border: 0; background: transparent; padding: var(--space-1); }
  .histogram { display: grid; grid-template-columns: repeat(10,minmax(0,1fr)); gap: .25rem; margin-block: var(--space-3) var(--space-5); }
  .bucket { display: grid; grid-template-rows: auto 8rem auto; text-align: center; font-size: clamp(.6rem,1.5vw,.85rem); }
  .bar-track { display: flex; align-items: end; background: var(--bg); border-block-end: 1px solid var(--border); }
  .bar { inline-size: 100%; background: var(--primary); border-radius: .2rem .2rem 0 0; }
  details { border: 1px solid var(--border); border-radius: var(--radius); margin-block: var(--space-2); padding: var(--space-2); }
  summary { cursor: pointer; overflow-wrap: anywhere; }
  summary strong { display: block; color: var(--success); }
  .question-track { background: var(--bg); border-radius: var(--radius); block-size: .65rem; overflow: hidden; margin-block: var(--space-1); }
  .question-track div { background: var(--success); block-size: 100%; }
  .option-track div { background: var(--primary); }
  .breakdown { padding: var(--space-2); }
  .option-row { display: flex; flex-wrap: wrap; justify-content: space-between; gap: var(--space-2); overflow-wrap: anywhere; }
  @media(max-width: 40rem) { .tabs { border: 1px solid var(--border); border-radius: var(--radius); padding: .2rem; gap: .2rem; } .tabs button { flex: 1; padding-inline: .3rem; border-radius: var(--radius); } .tabs button.active { border: 0; } .participant button { inline-size: 100%; } }
</style>
