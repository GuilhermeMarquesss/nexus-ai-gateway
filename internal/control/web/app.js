'use strict';

const byId = id => document.getElementById(id);
const tabs = document.querySelectorAll('nav button');
const number = value => value.toLocaleString('pt-BR');
let key = '', state, page = 'clients', session = 0;

function element(tag, text, cls) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (cls) node.className = cls;
  return node;
}

function logout() {
  session++;
  key = '';
  state = null;
  byId('content').replaceChildren();
  byId('login').reset();
  byId('login').hidden = false;
  byId('panel').hidden = byId('tools').hidden = true;
  byId('notice').textContent = '';
}

async function request(change) {
  const current = session;
  const options = {headers: {Authorization: 'Bearer ' + key}, redirect: 'error'};
  if (change) {
    options.method = 'PUT';
    options.headers['Content-Type'] = 'application/json';
    options.body = JSON.stringify({...change, revision:state.revision});
  }
  byId('notice').textContent = 'Aguarde…';
  try {
    const response = await fetch('api', options);
    const data = await response.json();
    if (current !== session) return;
    if (response.status === 401) {
      logout();
      byId('notice').textContent = 'Chave administrativa inválida.';
      return;
    }
    if (!response.ok) {
      byId('notice').textContent = response.status === 409
        ? 'A configuração mudou. Atualize o painel antes de editar.'
        : 'Alteração recusada. Confira os valores e a disponibilidade da auditoria.';
      return;
    }
    if (state && state.revision > data.revision) return;
    state = data;
    byId('login').hidden = true;
    byId('tools').hidden = byId('panel').hidden = false;
    byId('notice').textContent = change ? 'Alteração registrada.' : '';
    render();
  } catch {
    if (current === session) byId('notice').textContent = 'Falha de conexão. Atualize para conferir o estado.';
  }
}

function checkbox(parent, title, checked) {
  const label = element('label');
  const box = element('input');
  box.type = 'checkbox';
  box.checked = checked;
  label.append(box, title);
  parent.append(label);
  return box;
}

function editor(id, item, client) {
  const form = element('form', undefined, 'card');
  const heading = element('div', undefined, 'row');
  heading.append(element('h2', id));
  const enabled = checkbox(heading, client ? 'Chave ativa' : 'Modelo ativo', item.enabled);
  const actions = element('div', undefined, 'row');
  form.append(heading);
  const aliases = [];
  const limit = element('input');
  if (client) {
    const stats = element('div', undefined, 'stats');
    for (const [field, title] of [['available','Disponíveis'],['reported','Confirmados'],['reserved','Reservados'],['unconfirmed','Sem confirmação']]) {
      const value = element('div');
      value.append(element('p',title), number(item[field + '_tokens']));
      stats.append(value);
    }
    const options = element('div', undefined, 'options');
    for (const alias of Object.keys(state.models)) {
      aliases.push([alias,checkbox(options,alias,item.aliases.includes(alias))]);
    }
    form.append(stats,element('small','MODELOS PERMITIDOS'),options);
    const label = element('label','Limite em tokens');
    Object.assign(limit,{type:'number',required:true,min:4608,max:Number.MAX_SAFE_INTEGER,value:item.limit_tokens});
    label.append(limit);
    actions.append(label);
  } else {
    actions.append(element('p',item.name + ' · ' + item.adapter + (item.fallback ? ' · Alternativa: ' + item.fallback : '')));
  }
  const save = element('button','Salvar','primary');
  actions.append(save);
  form.append(actions);
  form.onsubmit = async event => {
    event.preventDefault();
    const change = {id,kind:client?'client':'model',enabled:enabled.checked};
    if (client) {
      change.limit_tokens = limit.valueAsNumber;
      change.aliases = aliases.filter(([,box]) => box.checked).map(([name]) => name);
    }
    save.disabled = true;
    await request(change);
    save.disabled = false;
  };
  return form;
}

function render() {
  byId('revision').textContent = 'GATEWAY LOCAL  /  REVISÃO ' + state.revision;
  tabs.forEach(tab => tab.setAttribute('aria-pressed',tab.dataset.page===page));
  const content = byId('content');
  content.replaceChildren();
  if (page === 'audit') {
    content.append(element('p','Últimas 100 alterações salvas. Data e hora locais.','help'));
    if (!state.audit?.length) content.append(element('p','Nenhuma alteração registrada.','card'));
    for (const entry of [...(state.audit || [])].reverse()) {
      const card = element('article',undefined,'card');
      const client = entry.kind === 'client';
      const description = [entry.enabled?'Ativo':'Suspenso'];
      if (client) description.push(number(entry.limit_tokens)+' tokens',entry.aliases.join(', ') || 'Sem modelos');
      card.append(element('small','#'+(entry.revision+1)+' · '+entry.actor+' · '+new Date(entry.at).toLocaleString('pt-BR')),
        element('h2',(client?'Cliente · ':'Modelo · ')+entry.id),element('p',description.join(' · ')));
      content.append(card);
    }
    return;
  }
  content.append(element('p',page==='clients'?'A permissão também vale para o destino alternativo. O consumo zera ao reiniciar o gateway.':'Suspender um alias impede seu uso direto e como alternativa.','help'));
  for (const [id,item] of Object.entries(state[page])) content.append(editor(id,item,page==='clients'));
}

byId('login').onsubmit = event => {
  event.preventDefault();
  session++;
  key = byId('secret').value.trim();
  byId('secret').value = '';
  request();
};
byId('exit').onclick = logout;
byId('reload').onclick = () => request();
tabs.forEach(tab => tab.onclick = () => { page = tab.dataset.page; render(); });
window.addEventListener('pagehide', logout);
