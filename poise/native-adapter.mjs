#!/usr/bin/env node
// Framework adapter. The Go engine supplies the exact targets and resolved assertion sites.
import fs from 'node:fs';
import {runTargets} from './runtime.mjs';

try {
  const request=JSON.parse(fs.readFileSync(0,'utf8'));
  if(request.schema!==1)throw Error('Unsupported request.');
  const graph=request;
  const selected=new Set([...graph.checks,...graph.journeys].map(t=>t.key));
  if(!selected.size)throw Error('Missing execution targets.');
  const {runs,clips}=runTargets(['.'],graph,{selected});
  console.log(JSON.stringify({schema:1,runs,clips}));
} catch(error){
  console.error(error.message);
  process.exitCode=2;
}
