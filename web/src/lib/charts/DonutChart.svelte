<script>
import {chartTooltip} from './tooltip.js';
import ChartData from './ChartData.svelte';
import {language,formatNumber} from '../../preferences.js';
/** @type {{label:string,items:{label:string,value:number,tone?:string}[]}} */
let {label,items}=$props();
let total=$derived(items.reduce((sum,item)=>sum+item.value,0));
let segments=$derived(items.map((item,index)=>({...item,offset:items.slice(0,index).reduce((sum,current)=>sum+current.value,0)/Math.max(1,total)*100,length:item.value/Math.max(1,total)*100})));
</script>
<div class="donut chart-enter" use:chartTooltip role="group" aria-label={label}>
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<svg viewBox="0 0 120 120" role="img" aria-label={label}><circle cx="60" cy="60" r="45" fill="none" stroke="var(--surface-muted)" stroke-width="17"/>{#each segments as item}<circle cx="60" cy="60" r="45" fill="none" stroke={'var(--'+(item.tone??'primary')+')'} stroke-width="17" pathLength="100" stroke-dasharray={item.length+' '+(100-item.length)} stroke-dashoffset={-item.offset} transform="rotate(-90 60 60)" tabindex="0" role="img" data-chart-tip={item.label+': '+formatNumber(item.value,$language)} aria-label={item.label+': '+formatNumber(item.value,$language)}><title>{item.label}: {formatNumber(item.value,$language)}</title></circle>{/each}<text x="60" y="66" text-anchor="middle" fill="var(--text)" font-size="24" font-weight="700">{formatNumber(total,$language)}</text></svg>
<ul>{#each items as item}<li><span style:background={'var(--'+(item.tone??'primary')+')'}></span>{item.label}<b>{formatNumber(item.value,$language)}</b></li>{/each}</ul><ChartData {label} {items}/>
</div>
<style>.donut{display:flex;flex-wrap:wrap;align-items:center;gap:var(--space-3)}svg{width:min(100%,10rem);margin-inline:auto}ul{flex:1;min-inline-size:8rem;list-style:none;padding:0}li{display:flex;align-items:center;gap:var(--space-2);margin-block:var(--space-1)}li span{inline-size:.75rem;block-size:.75rem;border-radius:50%;flex:none}li b{margin-inline-start:auto}</style>
