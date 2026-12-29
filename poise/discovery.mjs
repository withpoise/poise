// Read-only source adapter. The engine supplies candidate source text or a
// prospective edit. Never load a target as a module or write the overlay.
import fs from 'node:fs';
import {createRequire} from 'node:module';
import {Ajv} from './deps.mjs';
const require=createRequire(import.meta.url);
function validate(entries){
  const ajv=new Ajv({allErrors:true});
  for(const [file,row] of Object.entries(entries)){
    const kind={links:'links',journeys:'journey',screens:'screen','config.json':'config'}[file.split('/')[1]];
    if(!['links','journey','screen','config'].includes(kind))throw Error('Unknown declaration');
    if(!ajv.validate(require('./schema/'+kind+'.schema.json'),row))
      throw Error(file+' '+ajv.errorsText(ajv.errors));
  }
}
import {codePath,parseTargets} from './syntax.mjs';

import {substitutions} from './substitutions.mjs';
function discover({schema,inputs={},sources=inputs,declarations,normalize,bindings,assertions:include}){
  if(schema!==1)throw Error('Unsupported discovery schema');
  if(declarations)validate(declarations);
  {
    if(normalize||bindings){
      const targets=Object.entries(sources).filter(([path])=>codePath(path)).flatMap(([path,body])=>
        parseTargets(path,body,normalize?substitutions:undefined).map(t=>{
          if(normalize||include)return t;
          const {source,assertions,...target}=t;
          return target;
        }));
      return {schema,targets};
    }
    const candidates=Object.entries(sources).flatMap(([path,text])=>{
      if(!codePath(path))throw Error('Expected a JavaScript or TypeScript file, got '+path);
      return parseTargets(path,text).map(({kind,path,line,name,runner,suite})=>({kind,path,line,name,runner,suite}));
    });
    return {schema,candidates};
  }
}

try{
  process.stdout.write(JSON.stringify(discover(JSON.parse(fs.readFileSync(0,'utf8')))));
}catch(error){
  process.stdout.write(JSON.stringify({schema:1,error:error.message}));
}
