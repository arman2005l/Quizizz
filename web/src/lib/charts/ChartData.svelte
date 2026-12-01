<script>
/** @type {{label:string,items:{label:string,value:number|null}[],suffix?:string}} */
let {label,items,suffix=''}=$props();
import {language,formatNumber} from '../../preferences.js';
</script>
<table class="chart-sr"><caption>{label}</caption><tbody>{#each items as item}<tr><th scope="row">{item.label}</th><td>{item.value===null?'—':formatNumber(Math.round(item.value*10)/10,$language)+suffix}</td></tr>{/each}</tbody></table>
