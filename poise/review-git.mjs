// An independent, protected Git branch. One empty-tree commit per signed
// decision. Never consult a project remote, tracking ref, index or hook.
import fs from 'node:fs';
import {join,relative,isAbsolute} from 'node:path';
import {tmpdir} from 'node:os';
import {randomUUID} from 'node:crypto';
import {spawnSync} from 'node:child_process';

const branch='refs/heads/poise-reviews';
const oid=/^[0-9a-f]{40}$/;
const requireThat=(ok,message)=>{if(!ok)throw Error(message);};
const marker=repo=>'Poise reviews v1 · '+repo+' · ';
function isolated(root,remote,fn){
  requireThat(typeof remote==='string'&&!/[\x00-\x20]/.test(remote),'Invalid review remote.');
  if(isAbsolute(remote)){
    let outside=false;
    try{outside=relative(fs.realpathSync(root),fs.realpathSync(remote)).startsWith('../');}catch{}
    requireThat(outside,'Use an accessible Git remote outside the checkout.');
  }else{
    requireThat(/^(https|ssh):\/\/[^/]+\/.+/.test(remote),'Use HTTPS, SSH or an absolute Git remote.');
    const url=new URL(remote);
    requireThat(!url.password&&!url.search&&!url.hash&&!(url.protocol==='https:'&&url.username),
      'Use credentials outside the review URL.');
  }
  const cwd=fs.mkdtempSync(join(tmpdir(),'poise-reviews-'));
  const env=Object.fromEntries(Object.entries(process.env).filter(([k])=>!k.startsWith('GIT_')));
  Object.assign(env,{GIT_TERMINAL_PROMPT:'0',GIT_NO_REPLACE_OBJECTS:'1',
    GIT_AUTHOR_NAME:'Poise',GIT_AUTHOR_EMAIL:'reviews@poise.invalid',
    GIT_COMMITTER_NAME:'Poise',GIT_COMMITTER_EMAIL:'reviews@poise.invalid'});
  // All Git operations originate in the disposable repository. Only the
  // explicit policy URL is used. Keep transport output out of diagnostics.
  const git=(args,input)=>{
    const result=spawnSync('git',['-c','protocol.allow=never','-c','protocol.file.allow=always',
      '-c','protocol.https.allow=always','-c','protocol.ssh.allow=always',...args],
      {cwd,env,input,encoding:'utf8',timeout:30000,maxBuffer:64*1024*1024});
    if(result.status!==0)throw Error(args[0]==='push'?
      'Review publication not confirmed. Refresh and sync before retrying.':
      'Unable to verify poise-reviews ('+args[0]+'). Check the trusted remote and access.');
    return result.stdout.trimEnd();
  };
  try{
    git(['init','--bare','--object-format=sha1','-q']);
    const tree=git(['mktree'],'');
    function append(parent,message){
      const commit=git(['commit-tree',tree,...(parent?['-p',parent]:[])],message+'\n');
      // Ordinary fast-forward only. A competing writer creates a sibling
      // commit, so the server rejects this update and the reviewer retries.
      git(['push','--porcelain',remote,commit+':'+branch]);
      return commit;
    }
    return fn({git,tree,append});
  }finally{fs.rmSync(cwd,{recursive:true,force:true});}
}

export function initializeLedger(root,repo,remote){
  return isolated(root,remote,({append})=>({remote,genesis:append(null,marker(repo)+randomUUID())}));
}

// The records are JSON on a single line. Git commit authors and timestamps
// carry no authority. The caller verifies the per-change signatures.
export function readLedger(root,{remote,genesis},repo){
  requireThat(typeof genesis==='string'&&oid.test(genesis),'Pin the review ledger genesis in the trusted policy.');
  return isolated(root,remote,({git,tree})=>{
    git(['fetch','--no-tags','--no-recurse-submodules',remote,branch]);
    const tip=git(['rev-parse','FETCH_HEAD']);
    const log=git(['log','--reverse','--no-show-signature','--format=%H %T %P%n%B%x00',tip]);
    const byId=new Map();
    let previous='';
    for(const entry of log.split('\0').slice(0,-1)){
      const [header,title,blank,json,...rest]=entry.trim().split('\n');
      const [hash,treeId,...parents]=header.split(' ');
      requireThat(oid.test(hash)&&treeId===tree&&parents.join(' ')===previous,'Review history is not linear.');
      if(!previous){
        requireThat(hash===genesis&&title?.startsWith(marker(repo))&&!json,'Wrong review ledger genesis or project.');
      }else{
        requireThat(blank===''&&json&&!rest.length,'Invalid review commit.');
        const record=JSON.parse(json),id=record?.decision?.change;
        requireThat(title==='Poise review · '+id&&typeof id==='string'&&/^[a-z][a-z0-9_-]*$/.test(id),
          'Invalid review change.');
        if(!byId.has(id))byId.set(id,[]);
        byId.get(id).push(record);
      }
      previous=hash;
    }
    requireThat(previous===tip,'Incomplete review history.');
    return {tip,byId};
  });
}

export function publishRecord(root,ledger,repo,tip,record){
  return isolated(root,ledger.remote,({git,append})=>{
    git(['fetch','--no-tags','--no-recurse-submodules',ledger.remote,branch]);
    requireThat(git(['rev-parse','FETCH_HEAD'])===tip,'Review ledger advanced. Refresh and sync before signing again.');
    requireThat(record.decision.repo===repo&&record.decision.ledger===ledger.genesis,'Wrong review ledger.');
    return append(tip,'Poise review · '+record.decision.change+'\n\n'+JSON.stringify(record));
  });
}
