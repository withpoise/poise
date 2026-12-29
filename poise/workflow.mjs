// Short forms over the same proposal, review and baseline machinery used by CI.
// A prepared baseline is local until an independently selected Git tree contains it.
import fs from 'node:fs';
import {spawnSync} from 'node:child_process';
import {isAbsolute,join,relative} from 'node:path';
import {fileURLToPath} from 'node:url';
import {createInterface} from 'node:readline/promises';
import {changeCommand} from './changes.mjs';
import {decide} from './decisions.mjs';
import {directory,gitTree} from './sources.mjs';
import {inspect} from './inspect.mjs';
import {lastRun} from './project.mjs';

export const primaryUsage=`Everyday workflow
  poise init                            Set up the project
  poise show [DOCUMENT]                 Explore linked behaviour
  poise change "Title" [--rule ID --text TEXT]   Propose and apply an edit
  poise check [--full]                  Check behaviour and save open work
  poise review [ID]                     Review the change and its evidence
  poise approve [ID] [--key PATH]       Confirm, verify and prepare integration

Advanced commands`;

export function chooseChange(args,root=process.cwd()){
  if(args.length&&!args[0].startsWith('-'))return [...args];
  const {changes}=changeCommand('changes',[],{root});
  if(!changes.length)throw Error('No open changes. Run poise changes --all for history.');
  if(changes.length!==1)throw Error('Choose a change ID: '+changes.map(c=>c.id).join(', '));
  return [changes[0].id,...args];
}

export function quickChange(args){
  const [first,...rest]=args;
  if(!first||['open','resolve','apply','close','archive'].includes(first))return false;
  return first==='--title'||/\s/.test(first)||rest.includes('--rule')||rest.includes('--base');
}

async function askForEdit(root){
  const rules=inspect([root]).rules.filter(r=>r.inline);
  if(!rules.length)throw Error('Link a Markdown rule with poise link first.');
  const terminal=createInterface({input:process.stdin,output:process.stderr});
  try{
    for(const rule of rules)process.stderr.write(rule.key+' · '+rule.text.replace(/\p{Cc}/gu,' ')+'\n');
    const key=(await terminal.question('Rule ID: ')).trim();
    if(!key||!rules.some(r=>r.key===key||r.key.endsWith('/'+key)))throw Error('Unknown rule.');
    return ['--rule',key,'--text',await terminal.question('New wording: ')];
  }finally{terminal.close();}
}

export async function propose(args,{root=process.cwd(),json=false}={}){
  const options=[...args];
  if(options[0]==='--title')options.shift();
  const title=options.shift()?.trim();
  if(!title||title.startsWith('-'))throw Error('Supply a change title.');
  const id=title.toLowerCase().replace(/[^a-z0-9]+/g,'-').replace(/^-|-$/g,'');
  if(!/^[a-z]/.test(id))throw Error('Use a title starting with a letter, or poise change open with an explicit ID.');
  if(!options.includes('--rule')&&!options.includes('--base')){
    if(!json&&process.stdin.isTTY&&process.stderr.isTTY)options.push(...await askForEdit(root));
    else options.push('--base','HEAD');
  }
  const run=(cmd,...params)=>changeCommand(cmd,params,{root});
  const proposal=run('change','open',id,'--title',title,...options);
  const overlap=run('changes').overlaps.filter(o=>o.changes.includes(id));
  if(overlap.length)return {schema:1,id,proposal,overlaps:overlap,blocked:true,state:'overlap',
    message:'Opened '+id+'. Resolve overlapping changes before applying. Markdown unchanged.'};
  const applied=run('change','apply',id);
  const view=run('change',id);
  return {...view,proposal,documents:applied.documents,message:'Opened '+id+' · '+view.rules.length+
    ' rules · '+view.checks.length+' checks · '+view.journeys.length+' journeys\nRun poise check.'};
}

export function reviewArgs(args,root=process.cwd()){
  const selected=chooseChange(args,root);
  if(!selected.some(a=>['--watch','--run','--last'].includes(a))&&fs.existsSync(join(root,lastRun)))selected.push('--last');
  return selected;
}

// Compare the proposal and its decision against a caller-supplied trusted
// integration ref. A working-tree edit or a matching branch name is insufficient.
export function integrationStatus(view,ref,root=process.cwd()){
  if(!view.archive)throw Error('A prepared change is required.');
  const target=gitTree(root,ref);
  const source=directory(root);
  const file='.poise/changes/'+view.id+'.json';
  const receipts='.poise/decisions/'+view.id;
  const identical=path=>target.read(path)===source.read(path);
  const found=target.list('.poise/changes').includes(view.id+'.json');
  const present=found&&identical(file)&&source.list(receipts).filter(s=>s.endsWith('.json')).every(s=>identical(receipts+'/'+s));
  return {ref,commit:target.commit,state:present?'present in target':'pending merge'};
}

function integrationHook(root,payload){
  const path=process.env.POISE_INTEGRATION;
  if(!path)return 'pending merge';
  if(!isAbsolute(path)||!fs.lstatSync(path).isFile()||
      !relative(fs.realpathSync(root),fs.realpathSync(path)).startsWith('../'))
    throw Error('POISE_INTEGRATION must be a trusted executable outside the project.');
  const result=spawnSync(path,[],{cwd:root,input:JSON.stringify(payload),encoding:'utf8',timeout:60000,
    env:{...process.env,POISE_REVIEW_KEY:undefined,POISE_REVIEW_POLICY:undefined}});
  if(result.status!==0)throw Error('Integration handoff failed. The verified change remains local.');
  return 'submitted for integration';
}

export async function accept(args,root=process.cwd()){
  const [id,...flags]=chooseChange(args,root);
  if(flags.length&&!(flags.length===2&&flags[0]==='--key'))throw Error('Usage: poise approve [ID] [--key PATH]');
  if(changeCommand('change',[id],{root}).overlaps.length)throw Error('Resolve overlapping changes before approval.');
  const view=()=>changeCommand('review',[id,'--last'],{root});
  const current=view();
  if(current.overlaps.length)throw Error('Resolve overlapping changes before approval.');
  if(current.approval.status!=='approved'){
    const key=flags[1]??process.env.POISE_REVIEW_KEY;
    if(!key)throw Error('Supply --key PATH or set POISE_REVIEW_KEY outside the repository.');
    await decide('approve',[id,'--revision',current.revision,'--key',key],view,{root});
  }
  const signed=view();
  if(signed.approval.status!=='approved'||signed.revision!==current.revision)
    throw Error('Approval changed. Review again.');
  const cli=fileURLToPath(new URL('./cli.mjs',import.meta.url));
  const child=spawnSync(process.execPath,[cli,'check','--full','--require-review',id,'--save','--json'],
    {cwd:root,env:{...process.env,NODE_TEST_CONTEXT:undefined,POISE_REVIEW_KEY:undefined,POISE_INTEGRATION:undefined},
      maxBuffer:32*1024*1024,encoding:'utf8'});
  if(child.status!==0){
    return {schema:1,id,revision:signed.revision,state:'integration blocked',blocked:true,
      message:'Approval recorded. Full verification failed. Fix the issue and review again. The baseline is unchanged.'};
  }
  const fresh=view();
  if(fresh.revision!==signed.revision||fresh.approval.head!==signed.approval.head||fresh.blocked)
    throw Error('Approval changed during verification. Review again.');
  const prepared=changeCommand('change',['archive',id],{root});
  if(prepared.blocked)return {...prepared,message:prepared.reasons.join('\n')};
  const payload={schema:1,id,revision:signed.revision,decision:signed.approval.head,
    files:prepared.files,snapshots:inspect([root]).snapshots};
  const state=integrationHook(root,payload);
  return {...payload,state,blocked:false,message:'Approved '+id+' · '+state+'. Verify the combined checkout in protected CI.'};
}
