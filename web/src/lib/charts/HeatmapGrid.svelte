<script>
import {chartTooltip} from './tooltip.js';
import {language,formatNumber} from '../../preferences.js';
/** @type {{label:string,columns:string[],rows:{label:string,values:(number|null)[]}[],legend:{label:string,tone:string}[]}} */
let {label,columns,rows,legend}=$props();
/** @param {number|null} value */
function tone(value){return value===null?'muted':value>=80?'success':value>=50?'primary':value>=30?'warning':'error'}
</script>
<div class="chart-enter" use:chartTooltip role="group" aria-label={label}>
<div class="heat-scroll"><table><caption class="chart-sr">{label}</caption><thead><tr><th scope="col">{label}</th>{#each columns as column}<th scope="col">{column}</th>{/each}</tr></thead><tbody>{#each rows as row}<tr><th scope="row" dir="auto">{row.label}</th>{#each row.values as value,index}<td><button class="cell" style:color={'var(--'+tone(value)+')'} style:background={'var(--'+(value===null?'surface-muted':tone(value)+'-soft')+')'} data-chart-tip={row.label+' · '+columns[index]+': '+(value===null?'—':formatNumber(Math.round(value),$language)+'%')} title={row.label+' · '+columns[index]+': '+(value===null?'—':formatNumber(Math.round(value),$language)+'%')} aria-label={row.label+' · '+columns[index]+': '+(value===null?'—':formatNumber(Math.round(value),$language)+'%')}><svg viewBox="0 0 48 30" aria-hidden="true"><rect width="48" height="30" rx="5" fill="transparent"/><text x="24" y="19" text-anchor="middle" fill="currentColor" font-size="13">{value===null?'—':formatNumber(Math.round(value),$language)+'%'}</text></svg></button></td>{/each}</tr>{/each}</tbody></table></div>
<div class="legend">{#each legend as item}<span style:color={'var(--'+item.tone+')'}>{item.label}</span>{/each}</div>
</div>
<style>.heat-scroll{overflow:auto;max-block-size:32rem}table{border-collapse:separate;border-spacing:3px;white-space:nowrap}th{text-align:start;font-size:var(--font-sm)}td{padding:0}.cell{display:block;width:3.5rem;min-block-size:2rem;padding:0;border:0}.cell svg{display:block;width:100%}.legend{display:flex;flex-wrap:wrap;gap:var(--space-3);font-size:var(--font-sm);font-weight:650;margin-block-start:var(--space-2)}</style>
