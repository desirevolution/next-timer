import assert from 'node:assert/strict';
import {LocalTimers} from '../internal/server/ui/js/local-timers.js';
globalThis.window={addEventListener(){},setInterval(){},setTimeout(){}};
let now=1000000, blocked=true, alarms=0;
Date.now=()=>now;
const data=new Map();
globalThis.localStorage={
  getItem:key=>data.get(key),
  setItem(key,value){if(blocked) throw Error('quota');data.set(key,value);}
};
const timers=new LocalTimers(()=>{},()=>alarms++);
assert.throws(()=>timers.start('A','1s'));
assert.equal(timers.all().length,0);
blocked=false;
const a=timers.start('A','1s');
blocked=true;
for(const action of ['pause','adjust','stop']){
  assert.throws(()=>timers.control(a.id,action,-1000));
  assert.equal(timers.all()[0].status,'running');
}
assert.equal(alarms,0);
assert.equal(timers.lastFinished,null);
blocked=false;
now+=1001;
assert.throws(()=>timers.control(a.id,'pause'));
assert.equal(timers.read()[0].status,'finished');
timers.tick();
assert.equal(alarms,1);
const b=timers.start('B','168h');
now+=61000;
assert.throws(()=>timers.control(b.id,'adjust',60000));
timers.control(b.id,'stop');
assert.equal(timers.readLastFinished().duration,'604800000ms');
console.log('Local timer persistence and duration checks passed');
const {parseAdjustment,adjustmentRemaining}=await import('../internal/server/ui/js/local-timers.js');
for(const [text,ms] of [['+2m30s',150000],['-45s',-45000],['+1h 30m',5400000],['-168h',-604800000],['+1.5s',1500]])assert.equal(parseAdjustment(text),ms);
for(const value of ['1m','+-1m','--1m','+0s','+999ms','+169h','+1 0m','+5','+1m name','+1m-2s'])assert.throws(()=>parseAdjustment(value),Error,value);
assert.equal(adjustmentRemaining(180000,180000,150000),330000);
assert.equal(adjustmentRemaining(30000,30000,-45000),0);
assert.throws(()=>adjustmentRemaining(604800000,180000,60000));
assert.throws(()=>adjustmentRemaining(1000,1000,500));
const adjusted=timers.start('adjust','3m');
timers.control(adjusted.id,'pause');
timers.control(adjusted.id,'adjust',parseAdjustment('+2m30s'));
assert.equal(timers.all().find(t=>t.id===adjusted.id).remaining_ms,330000);
timers.control(adjusted.id,'adjust',parseAdjustment('-168h'));
assert.equal(timers.all().find(t=>t.id===adjusted.id).status,'finished');
assert.equal(alarms,2);
assert.throws(()=>timers.control(adjusted.id,'adjust',60000));
assert.equal(alarms,2);
console.log('Signed adjustment parsing, bounds, pause and single completion passed');

// A delayed storage event must not cause either client's writes to overwrite the other.
const one=new LocalTimers(()=>{},()=>{}),two=new LocalTimers(()=>{},()=>{});
const x=one.start('First tab','2m'), y=two.start('Second tab','2m');
assert.ok(one.read().some(t=>t.id===x.id)&&one.read().some(t=>t.id===y.id));
one.control(y.id,'pause');
two.control(x.id,'pause');
assert.equal(one.read().find(t=>t.id===x.id).status,'paused');
assert.equal(one.read().find(t=>t.id===y.id).status,'paused');
