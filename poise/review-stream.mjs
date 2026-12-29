import fs from 'node:fs';
import {setTimeout as delay} from 'node:timers/promises';
import {once} from 'node:events';
import {changeCommand} from './changes.mjs';
import {lastRun} from './project.mjs';
import {directory} from './sources.mjs';

function snapshot(id){
  const read=()=>fs.existsSync(lastRun)?directory('.').read(lastRun):null;
  const raw=read(),saved=JSON.parse(raw);
  if(saved?.incomplete){
    if(!Number.isSafeInteger(saved.pid)||saved.pid<=0)throw Error('Interrupted check');
    try{process.kill(saved.pid,0);}catch{throw Error('Interrupted check. Rerun poise check --save.');}
  }
  const running=!!saved?.incomplete;
  const review=changeCommand('review',[id,...(saved&&!running?['--last']:[])]);
  if(read()!==raw)return null; // A save raced this read. Never pair two different runs.
  if(running)Object.assign(review,{state:'checking',blocked:true,canApprove:false});
  return {review,run:{id:saved?.id??null,running},events:saved?.events??[]};
}

export async function watchReview(id){
  let seq=0,previous,last,seen=0;
  const out=process.stdout;
  out.on('error',err=>{if(err.code!=='EPIPE')throw err;});
  while(!out.destroyed){
    let frame;
    try{frame=snapshot(id);}
    catch(e){frame={review:null,run:null,error:e.message};}
    const emit=async(event,detail={})=>{
      const {review,run,error}=frame;
      if(!out.write(JSON.stringify({schema:1,seq:++seq,event,review,run,error,...detail})+'\n')&&!out.destroyed)
        await once(out,'drain');
    };
    const next=JSON.stringify(frame);
    if(frame&&next!==last){
      const {review,run,events}=frame;
      if(!review)await emit('review.unavailable');
      else if(!previous?.review){
        await emit('review.snapshot');
        seen=events.length;
      }else{
        const started=run.id&&run.id!==previous.run.id;
        const finished=run.id&&!run.running&&(started||previous.run.running);
        if(started){seen=0;await emit('check.started');}
        for(const entry of events.slice(seen)){
          const keys=review.journeys.map(j=>j.key).filter(k=>entry.keys?.includes(k));
          if(keys.length)await emit('journey.started',{keys});
        }
        seen=events.length;
        if(finished){
          for(const j of review.journeys){
            if(['passed','failed'].includes(j.status))await emit('journey.'+j.status,{key:j.key});
            if(j.recording)await emit('recording.available',{key:j.key,recording:j.recording});
          }
          await emit('check.finished');
        }else if(!started)await emit('review.changed');
      }
      last=next;
      previous=frame;
    }
    await delay(600);
  }
}
