<script>
import {chartTooltip} from './tooltip.js';
import {language,formatNumber} from '../../preferences.js';
import ChartData from './ChartData.svelte';
/** @type {{label:string,items:{label:string,value:number,tone?:string}[],max?:number,suffix?:string,onselect?:(index:number)=>void}} */
let {label,items,max=100,suffix='%',onselect}=$props();
</script>
<div class="bars chart-enter" use:chartTooltip role="group" aria-label={label}>
{#each items as item,index}
{#snippet content()}<span dir="auto">{item.label}</span><strong>{formatNumber(Math.round(item.value*10)/10,$language)}{suffix}</strong><svg viewBox="0 0 100 4" preserveAspectRatio="none" aria-hidden="true"><rect width="100" height="4" rx="2" fill="var(--surface-muted)"/><rect x={$language==='fa'?100-Math.min(100,Math.max(0,item.value/max*100)):0} width={Math.min(100,Math.max(0,item.value/max*100))} height="4" rx="2" fill={'var(--'+(item.tone??'primary')+')'}/></svg>{/snippet}
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
{#if onselect}<button class="bar-row" data-chart-tip={item.label+': '+formatNumber(item.value,$language)+suffix} title={item.label+': '+formatNumber(item.value,$language)+suffix} onclick={()=>onselect?.(index)}>{@render content()}</button>{:else}<div class="bar-row" tabindex="0" role="img" data-chart-tip={item.label+': '+formatNumber(item.value,$language)+suffix} aria-label={item.label+': '+formatNumber(item.value,$language)+suffix} title={item.label+': '+formatNumber(item.value,$language)+suffix}>{@render content()}</div>{/if}
{/each}<ChartData {label} {items} {suffix}/>
</div>
<style>.bars{display:grid;gap:var(--space-2)}.bar-row{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:var(--space-1) var(--space-2);text-align:start;overflow-wrap:anywhere;padding:var(--space-2);border:1px solid var(--border);border-radius:var(--radius)}svg{grid-column:1/-1;width:100%;height:.55rem}</style>
