// Short synchronous critical sections across tabs. Never repeat a callback that already ran.
let locksFailed=false, gateDB, gateFailed=false, warnedUncoordinated=false;
// IndexedDB read/write transactions are serialized across connections with
// overlapping store scopes, even on HTTP origins without Web Locks. The
// empty store acts only as a gate: alarm data stays in localStorage.
function withIndexedGate(key,fn){
  const idb=globalThis.window?.indexedDB;
  if(!gateFailed&&typeof idb?.open==='function'&&window.location?.origin!=='null'){
    gateDB??=new Promise((resolve,reject)=>{
      const request=idb.open('nexttimer.alarm-coordination.v1',1);
      request.onupgradeneeded=()=>request.result.createObjectStore('gate');
      request.onerror=()=>reject(request.error);
      request.onblocked=()=>reject(Error('Alarm coordination database blocked'));
      request.onsuccess=()=>{
        const db=request.result;
        if(gateFailed){db.close();return;}
        db.onversionchange=()=>{db.close();gateDB=null;};
        resolve(db);
      };
    });
    let entered=false;
    return gateDB.then(db=>new Promise((resolve,reject)=>{
      const tx=db.transaction('gate','readwrite');
      const request=tx.objectStore('gate').get(key);
      let result;
      request.onsuccess=()=>{
        entered=true;
        try{result=fn();}catch(error){reject(error);}
      };
      tx.oncomplete=()=>resolve(result);
      tx.onabort=()=>reject(tx.error||Error('Alarm coordination transaction aborted'));
      tx.onerror=()=>reject(tx.error||Error('Alarm coordination transaction failed'));
    })).catch(error=>{
      if(entered)throw error;
      gateFailed=true;
      return uncoordinated(fn,error);
    });
  }
  return uncoordinated(fn);
}
function uncoordinated(fn,error){
  if(!warnedUncoordinated&&globalThis.window?.navigator){
    warnedUncoordinated=true;
    console.warn('NextTimer: browser coordination unavailable; cross-tab delivery is best effort.',error??'');
  }
  return fn();
}
export function runExclusive(key,fn) {
  const locks=globalThis.window?.navigator?.locks;
  if(!locksFailed&&typeof locks?.request==='function'){
    // A callback exception must not retry a side effect outside the lock.
    let entered=false;
    try{
      return locks.request(key,()=>{entered=true;return fn();}).catch(error=>{
        if(entered)throw error;
        locksFailed=true;return withIndexedGate(key,fn);
      });
    }catch{locksFailed=true;}
  }
  return withIndexedGate(key,fn);
}
