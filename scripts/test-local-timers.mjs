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
