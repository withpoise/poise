// Only invoked by check. Keep adapter logs off the result channel.
import fs from 'node:fs';
import {pathToFileURL} from 'node:url';
import {nativeProbe,withBuildCopy} from './native-probes.mjs';
try {
  const request=JSON.parse(fs.readFileSync(0,'utf8'));
  const {default:run}=await import(pathToFileURL(process.argv[2]).href);
  if(typeof run!=='function')throw Error('Export a default function from your adapter.');
  const original=request.assertions?.length?fs.readFileSync(request.test.path,'utf8'):null;
  const probe=original===null?null:nativeProbe(request.test,original,request.assertions);
  if(probe)request.probe={source:probe.source,collect:probe.collect,
    build:(root,fn)=>withBuildCopy(root,request.test.path,original,probe.source,fn)};
  const result=await run(request);
  if(probe){
    const named=result.observations??[];
    if(named.some(row=>request.assertions.some(a=>a.fingerprint===row.name)))
      throw Error('A named observation cannot replace a native assertion');
    result.observations=[...named,...probe.observations()];
  }
  fs.writeFileSync(3,JSON.stringify(result));
} catch(error) {
  console.error(error.message);
  process.exitCode=1;
}
