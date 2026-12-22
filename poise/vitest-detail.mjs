// The JSON reporter keeps the stack but truncates complex values. Capture the
// assertion diff separately, keyed by file and suite, without rerunning tests.
import {appendFileSync} from 'node:fs';
import {stripVTControlCharacters} from 'node:util';

export default class PoiseFailureDetail {
  onTestCaseResult(test){
    const result=test.result();
    if(result.state!=='failed'||!process.env.POISE_FAILURES)return;
    const error=result.errors?.[0];
    if(!error?.message)return;
    const suite=[];
    for(let parent=test.parent;parent?.type==='suite';parent=parent.parent)suite.unshift(parent.name);
    const diff=error.diff || (error.expected!==undefined && error.actual!==undefined?
      'Expected '+error.expected+'\nReceived '+error.actual:'');
    const detail=stripVTControlCharacters([error.message,diff].filter(Boolean).join('\n')).slice(0,2000);
    appendFileSync(process.env.POISE_FAILURES,JSON.stringify({path:test.module.moduleId,suite,name:test.name,detail})+'\n');
  }
}
