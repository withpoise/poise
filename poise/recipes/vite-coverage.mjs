// Opt in only on the browser test build. Record a module on function entry,
// not on import. Idle UI modules often share a bundle with the active screen.
import {relative,isAbsolute,sep} from 'node:path';
import {ts} from '../deps.mjs';

export function viteCoverage(root,roots){
  return {
    name:'poise-runtime-coverage',apply:'build',enforce:'post',
    transform(code,id,options){
      if(options?.ssr||!isAbsolute(id)||!/[.][cm]?[jt]sx?$/.test(id))return;
      const path=relative(root,id).split(sep).join('/');
      if(!roots.some(dir=>path.startsWith(dir+'/')))return;
      const file=ts.createSourceFile(path,code,ts.ScriptTarget.Latest,true);
      if(file.parseDiagnostics.length)throw Error('Cannot instrument '+path);
      const hit='globalThis.__poiseFile?.('+JSON.stringify(path)+')';
      const edits=[];
      function visit(n){
        if(ts.isFunctionLike(n)&&n.body){
          const body=n.body;
          if(ts.isBlock(body)){
            // Preserve directive prologues such as "use strict".
            let pos=body.getStart(file)+1;
            for(const s of body.statements){
              if(!ts.isExpressionStatement(s)||!ts.isStringLiteral(s.expression))break;
              pos=s.end;
            }
            edits.push([pos,';'+hit+';']);
          }else if(ts.isArrowFunction(n)){
            edits.push([body.getStart(file),'('+hit+',('],[body.end,'))']);
          }
        }
        ts.forEachChild(n,visit);
      }
      visit(file);
      if(!edits.length)return;
      for(const [at,text] of edits.sort((a,b)=>b[0]-a[0]))code=code.slice(0,at)+text+code.slice(at);
      return {code,map:null};
    }
  };
}
