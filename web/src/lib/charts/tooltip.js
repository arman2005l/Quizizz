/** @param {HTMLElement} node */
export function chartTooltip(node) {
  const tip=document.createElement('div');
  tip.className='chart-tooltip';
  tip.setAttribute('role','tooltip');
  tip.hidden=true;
  node.append(tip);
  /** @param {Event} event */
  function show(event){
    const target=event.target instanceof Element?event.target.closest('[data-chart-tip]'):null;
    if(!target)return;
    tip.textContent=target.getAttribute('data-chart-tip');
    tip.hidden=false;
  }
  function hide(){tip.hidden=true;}
  node.addEventListener('pointerover',show);
  node.addEventListener('focusin',show);
  node.addEventListener('pointerleave',hide);
  node.addEventListener('focusout',hide);
  return {destroy(){node.removeEventListener('pointerover',show);node.removeEventListener('focusin',show);node.removeEventListener('pointerleave',hide);node.removeEventListener('focusout',hide);tip.remove();}};
}
