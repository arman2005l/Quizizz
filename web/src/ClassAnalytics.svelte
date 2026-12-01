<script>
  import Skeleton from './lib/ui/Skeleton.svelte';
  import {onMount} from 'svelte';
  import {api,errorCode} from './api.js';
  import {language,messages,formatDate,formatNumber} from './preferences.js';
  import ErrorMessage from './ErrorMessage.svelte';
  /** @type {{id:string}} */
  let {id} = $props();
  let copy = $derived(messages[$language]);
  /** @type {[keyof import('./api.js').ClassStudent,string][]} */
  let columns = $derived([['name',copy.name],['student_id',copy.studentId],['match_basis',copy.matchBasis],['exams_taken',copy.examsTaken],['exams_missed',copy.examsMissed],['average_percent',copy.metrics.average],['best_percent',copy.bestPercent],['latest_percent',copy.latestPercent]]);
  let endpoint = $derived('/teacher/classes/'+id);
  /** @type {import('./api.js').ClassAnalytics | undefined} */
  let data = $state();
  let pending = $state(true);
  let error = $state('');
  let search = $state('');
  /** @type {keyof import('./api.js').ClassStudent} */
  let sortBy = $state('name');
  let ascending = $state(true);
  /** @param {string} value */
  function normalize(value) {
    return value.normalize('NFC').trim().replace(/\s+/g,' ').replace(/[يى]/g,'ی').replace(/ك/g,'ک').toLowerCase();
  }
  let students = $derived((data?.students ?? []).filter(student => {
    const query=normalize(search);
    return normalize(student.name).includes(query) || normalize(student.student_id).includes(query);
  }).sort((left,right) => {
    let first=left[sortBy], second=right[sortBy];
    let comparison=typeof first==='number' && typeof second==='number' ? first-second : String(first).localeCompare(String(second),$language);
    return ascending ? comparison : -comparison;
  }));
  /** @param {keyof import('./api.js').ClassStudent} key */
  function sort(key) {
    if(sortBy===key) ascending=!ascending;
    else {sortBy=key;ascending=key==='name'||key==='student_id'||key==='match_basis';}
  }
  /** @param {keyof import('./api.js').ClassStudent} key */
  function sortState(key) {
    return sortBy===key ? (ascending ? 'ascending' : 'descending') : 'none';
  }
  /** @param {number} value */
  function number(value) {return formatNumber(Math.round(value*10)/10,$language);}
  /** @param {number} value */
  function percent(value) {return number(value)+'%';}
  onMount(async () => {
    try {data=await api(endpoint+'/analytics');}
    catch(failure){error=errorCode(failure);}
    finally{pending=false;}
  });
  let chartWidth=$derived(Math.max(320,(data?.exams.length??0)*54+56));
  /** @param {number} index */
  function chartX(index) {return 44+index*54;}
</script>

<a class="back-link" href="/">{copy.backToQuizzes}</a>
{#if pending}<Skeleton label={copy.waiting}/>{/if}
<ErrorMessage code={error}/>
{#if data}
  <h1 dir="auto">{data.class.name} · {copy.classAnalytics}</h1>
  {#if data.class.description}<p dir="auto">{data.class.description}</p>{/if}
  <section class="panel">
    <h2>{copy.classOverview}</h2>
    <div class="metrics">
      <article><span>{copy.examsHeld}</span><strong>{number(data.exams_held)}</strong></article>
      <article><span>{copy.averageParticipation}</span><strong>{number(data.average_participation)}</strong></article>
      <article><span>{copy.overallAverage}</span><strong>{percent(data.overall_average)}</strong></article>
    </div>
    {#if !data.exams.length}<p class="muted">{copy.noClassExams}</p>{/if}
  </section>
  <section class="panel">
    <h2>{copy.classTrend}</h2>
    {#if data.exams.length}
      <div class="scroll">
        <svg role="img" aria-label={copy.classTrend} width={chartWidth} height="180" viewBox={'0 0 '+chartWidth+' 180'} style:direction="ltr">
          {#each [0,25,50,75,100] as tick}
            <line x1="38" x2={chartWidth-8} y1={144-tick*1.2} y2={144-tick*1.2} stroke="var(--border)"/>
            <text x="32" y={148-tick*1.2} text-anchor="end" fill="var(--muted)" font-size="10">{number(tick)}%</text>
          {/each}
          {#each data.exams as exam,index (exam.exam_id)}
            <rect x={chartX(index)} y={144-Math.min(100,Math.max(0,exam.average_percent))*1.2} width="34" height={Math.min(100,Math.max(0,exam.average_percent))*1.2} rx="3" fill="var(--primary)">
              <title>{exam.quiz_title} · {formatDate(exam.date,$language)} · {percent(exam.average_percent)}</title>
            </rect>
            <text x={chartX(index)+17} y="162" fill="var(--text)" text-anchor="middle" font-size="11">{number(index+1)}</text>
          {/each}
        </svg>
      </div>
      <div class="scroll">
        <table>
          <thead><tr><th scope="col">#</th><th scope="col">{copy.quizTitle}</th><th scope="col">{copy.examDate}</th><th scope="col">{copy.totalParticipants}</th><th scope="col">{copy.metrics.average}</th><th scope="col">{copy.metrics.median}</th></tr></thead>
          <tbody>{#each data.exams as exam,index (exam.exam_id)}
            <tr><td>{number(index+1)}</td><td><a href={'/quizzes/'+exam.quiz_id+'/exams/'+exam.exam_id} dir="auto">{exam.quiz_title}</a></td><td>{formatDate(exam.date,$language)}</td><td>{number(exam.participants)}</td><td>{percent(exam.average_percent)}</td><td>{percent(exam.median_percent)}</td></tr>
          {/each}</tbody>
        </table>
      </div>
    {:else}<p class="muted">{copy.noClassExams}</p>{/if}
  </section>
  <section class="panel">
    <h2>{copy.classStudents}</h2>
    <div class="row">
      <label class="grow">{copy.searchParticipants}<input type="search" bind:value={search} placeholder={copy.searchPlaceholder}/></label>
      <a href={'/api'+endpoint+'/export.csv'} download>{copy.exportCSV}</a>
    </div>
    {#if students.length}
      <p class="muted">{copy.approximateMatchHint}</p>
      <div class="scroll">
        <table>
          <thead><tr>
            {#each columns as [key,label] (key)}
              <th scope="col" aria-sort={sortState(key)}><button onclick={()=>sort(key)}>{label}{#if sortBy===key} {ascending?'↑':'↓'}{/if}</button></th>
            {/each}
          </tr></thead>
          <tbody>{#each students as student}
            <tr>
              <td dir="auto">{student.name}</td><td dir="auto">{student.student_id||'—'}</td>
              <td>{#if student.match_basis==='name_approx'}<span class="approx">{copy.approximateMatch}</span>{:else}{copy.studentId}{/if}</td>
              <td>{number(student.exams_taken)}</td><td>{number(student.exams_missed)}</td><td>{percent(student.average_percent)}</td><td>{percent(student.best_percent)}</td><td>{percent(student.latest_percent)}</td>
            </tr>
          {/each}</tbody>
        </table>
      </div>
    {:else}<p class="muted">{data.students.length?copy.noMatches:copy.noClassStudents}</p>{/if}
  </section>
  <section class="panel">
    <h2>{copy.hardestQuestions}</h2>
    {#if data.questions.length}
      <ol class="difficulty">
        {#each data.questions as question (question.question_id)}
          <li>
            <div class="row"><strong class="grow" dir="auto">{question.text}</strong><b>{percent(question.correct_percent)}</b></div>
            <p class="muted"><bdi>{question.quiz_title}</bdi> · {number(question.attempts)} {copy.finalizedAttempts}</p>
            <div class="meter"><span style:inline-size={Math.min(100,Math.max(0,question.correct_percent))+'%'}></span></div>
          </li>
        {/each}
      </ol>
    {:else}<p class="muted">{copy.noClassQuestions}</p>{/if}
  </section>
{/if}
<style>
  .panel{margin-block:var(--space-3)}
  .metrics{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,10rem),1fr));gap:var(--space-3)}
  .metrics article{display:grid;padding:var(--space-3);border:1px solid var(--border);border-radius:var(--radius)}
  .metrics strong{font-size:1.6rem;color:var(--primary)}
  .scroll{overflow-x:auto;max-inline-size:100%;margin-block-start:var(--space-3)}
  table{border-collapse:collapse;inline-size:100%;text-align:start}
  th,td{padding:var(--space-2);border-block-end:1px solid var(--border);text-align:start;white-space:nowrap}
  th button{border:0;background:transparent;text-align:start;padding-inline:0}
  .approx{background:var(--warning-soft);color:var(--warning);padding:var(--space-1);border-radius:var(--radius)}
  .difficulty{display:grid;gap:var(--space-3);padding-inline-start:var(--space-4)}
  .difficulty p{margin-block:var(--space-1)}
  .meter{block-size:.5rem;background:var(--primary-soft);border-radius:var(--radius)}
  .meter span{display:block;block-size:100%;background:var(--primary);border-radius:inherit}
</style>
