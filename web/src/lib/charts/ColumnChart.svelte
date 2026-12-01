<script>
import {chartTooltip} from './tooltip.js';
import ChartData from './ChartData.svelte';
import {language,formatNumber} from '../../preferences.js';
/** @type {{label:string,items:{label:string,value:number,tone?:string}[]}} */
let {label,items}=$props();
let max=$derived(Math.max(1,...items.map(item=>item.value)));
let width=$derived(Math.max(300,items.length*38));
</script>
<div class="chart-enter" use:chartTooltip role="group" aria-label={label}><svg viewBox={'0 0 '+width+' 170'} role="img" aria-label={label}>
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
{#each items as item,index}{@const x=($language==='fa'?items.length-index-1:index)*width/Math.max(1,items.length)}{@const height=item.value/max*115}<g tabindex="0" role="img" data-chart-tip={item.label+': '+formatNumber(item.value,$language)} aria-label={item.label+': '+formatNumber(item.value,$language)}><title>{item.label}: {formatNumber(item.value,$language)}</title><rect x={x+5} y={135-height} width={width/Math.max(1,items.length)-10} height={Math.max(1,height)} rx="4" fill={'var(--'+(item.tone??'primary')+')'}/><text x={x+width/Math.max(1,items.length)/2} y={130-height} text-anchor="middle" fill="var(--text)" font-size="11">{formatNumber(item.value,$language)}</text><text x={x+width/Math.max(1,items.length)/2} y="153" text-anchor="middle" fill="var(--muted)" font-size="10">{item.label}</text></g>{/each}
</svg><ChartData {label} {items}/></div>
<style>svg{display:block;width:100%;max-height:18rem}</style>
