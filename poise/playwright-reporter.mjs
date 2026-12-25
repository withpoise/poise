// Playwright loads this module alongside its JSON reporter. Only record
// locations and completion, never message text, arguments or assertion values.
import fs from 'node:fs';

export default class OutcomeReporter {
  attempts=[];
  events=new WeakMap();

  onStepEnd(test,result,step) {
    if(step.category!=='expect'||!step.location)return;
    const {file,line,column}=step.location;
    if(file!==test.location.file)return;
    if(!this.events.has(result))this.events.set(result,[]);
    const status=step.error?'failed':step.annotations?.some(a=>a.type==='skip')?'skipped':'passed';
    const site=step.parent?.category==='test.step' && /^poise:(\d+:\d+)$/.exec(step.parent.title)?.[1];
    this.events.get(result).push({line,column,status,...(site?{site}:{})});
  }

  onTestEnd(test,result) {
    this.attempts.push({id:test.id,file:test.location.file,name:test.title,
      project:test.parent.project()?.name,retry:result.retry,start:result.startTime.toISOString(),
      status:result.status,events:this.events.get(result)??[]});
  }

  onEnd() {
    fs.writeFileSync(process.env.POISE_PLAYWRIGHT_OUTPUT,JSON.stringify(this.attempts),{flag:'wx',mode:0o600});
  }
}
