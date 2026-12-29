import assert from 'node:assert/strict';
import {createStateSync} from '../internal/server/ui/js/state.js';

const reads=[], rendered=[];
const snapshot=(server_now_ms,name)=>({server_now_ms,name,timers:[]});
const sync=createStateSync((path,method,body)=>{
  if(path==='/state') return new Promise(resolve=>reads.push(resolve));
  return Promise.resolve(body);
},state=>rendered.push(state.name));

const first=sync.reload();
assert.equal(sync.reload(),first);
assert.equal(reads.length,1);
sync.apply(snapshot(20,'live'));
reads.shift()(snapshot(10,'obsolete'));
await first;
assert.deepEqual(rendered,['live']);

const tied=sync.reload();
sync.apply(snapshot(21,'new event'));
reads.shift()(snapshot(21,'same millisecond'));
await tied;
assert.equal(rendered.at(-1),'new event');

const before=sync.reload();
const mutation=sync.mutate('/timers','POST',{id:'A'});
await Promise.resolve();
assert.equal(reads.length,2);
reads.shift()(snapshot(22,'before write'));
await before;
assert.equal(rendered.at(-1),'new event');
assert.equal(sync.reload() instanceof Promise,true);
assert.equal(reads.length,1);
sync.apply(snapshot(23,'during refresh'));
reads.shift()(snapshot(24,'after write'));
assert.equal((await mutation).id,'A');
assert.equal(rendered.at(-1),'after write');
sync.apply(snapshot(23,'late SSE'));
assert.equal(rendered.at(-1),'after write');

await sync.mutate('/groups/order','PUT',snapshot(25,'groups'));
assert.equal(reads.length,0);
assert.equal(rendered.at(-1),'groups');
const old=sync.reload();
sync.reconnect();
sync.apply(snapshot(1,'reconnected'));
reads.shift()(snapshot(26,'old connection'));
await old;
assert.equal(rendered.at(-1),'reconnected');
console.log('State sync: shared reads, writes, delayed responses, SSE ordering and reconnect OK');
