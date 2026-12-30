import {ProgressScheduler, ProgressSound, readProgressSettings, saveProgressSettings} from './progress-audio.js?v=54';

export function initProgressSettings($,message) {
  const progressSound = new ProgressSound(status=>{
    const warning=$('progress-audio-warning');
    if(warning) warning.hidden=status!=='blocked'&&status!=='unavailable';
  });
  let progressSettings=readProgressSettings();
  const progressScheduler=new ProgressScheduler({
    milestone:(index,volume)=>progressSound.milestone(index,volume),
    tick:volume=>progressSound.tick(volume),
    silence:()=>progressSound.stop()
  },progressSettings);
  function syncProgressControls() {
    $('progress-milestones').checked=progressSettings.milestones;
    $('progress-ticking').checked=progressSettings.ticking;
    $('progress-min-duration').value=String(progressSettings.minDuration);
    $('progress-sound-threshold').hidden=!progressSettings.milestones;
    $('progress-volume').value=String(progressSettings.volume);
    $('progress-volume-label').value=`${progressSettings.volume} %`;
  }
  function updateProgressSettings() {
    try {
      progressSettings=saveProgressSettings({
        milestones:$('progress-milestones').checked,
        ticking:$('progress-ticking').checked,
        minDuration:Number($('progress-min-duration').value),
        volume:Number($('progress-volume').value)
      });
      progressScheduler.setSettings(progressSettings);
      progressSound.stop(); // Switching off takes effect immediately.
      if(progressSettings.milestones||progressSettings.ticking)void progressSound.unlock();
      syncProgressControls();
    } catch(e) {message(e.message,true);}
  }
  for(const id of ['progress-milestones','progress-ticking','progress-min-duration'])
    $(id).addEventListener('change',updateProgressSettings);
  $('progress-volume').addEventListener('input',updateProgressSettings);
  $('preview-progress-milestones').addEventListener('click',()=>progressSound.preview('milestones',progressSettings.volume/100));
  $('preview-progress-ticking').addEventListener('click',()=>progressSound.preview('ticks',progressSettings.volume/100));
  window.addEventListener('storage',e=>{
    if(e.key==='nexttimer.progress-audio.v1'){
      progressSettings=readProgressSettings();
      progressScheduler.setSettings(progressSettings);
      progressSound.stop();
      syncProgressControls();
    }
  });
  syncProgressControls();
  function unlock(){
    if(progressSettings.milestones||progressSettings.ticking)void progressSound.unlock();
  }
  document.addEventListener('pointerdown',unlock,{passive:true});
  document.addEventListener('keydown',unlock);
  return progressScheduler;
}
