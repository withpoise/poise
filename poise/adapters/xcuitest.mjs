// Requires macOS, Xcode and a destination. Run from the Xcode project root.
import {spawnSync,execFileSync} from 'node:child_process';
import {join,basename} from 'node:path';
import fs from 'node:fs';

export default async function run({test,options,artifacts,probe}){
  if(process.platform!=='darwin')throw Error('XCUITest requires Xcode on macOS.');
  const {scheme,destination,project,workspace}=options;
  if(!scheme||!destination||project&&workspace)throw Error('Supply a scheme, destination and at most one project or workspace.');
  if(test.suite?.length||!/^[-\w. ]+\/\w+\/test\w*$/.test(test.name))
    throw Error('Use Target/Class/testMethod without parentheses or --suite.');
  const [target,suite,method]=test.name.split('/');
  const source=fs.readFileSync(test.path,'utf8');
  if(!new RegExp('\\bclass\\s+'+suite+'\\b').test(source)||
    !new RegExp('\\bfunc\\s+'+method+'\\s*\\(').test(source))
    throw Error('Expected the selected class and method in '+test.path);
  const path=join(artifacts,'Test.xcresult');
  const execute=cwd=>spawnSync('xcodebuild',['test','-scheme',scheme,'-destination',destination,
    ...project?['-project',project]:[],...workspace?['-workspace',workspace]:[],
    '-only-testing:'+test.name,'-parallel-testing-enabled','NO','-resultBundlePath',path],
    {cwd,stdio:['ignore',probe?'pipe':'ignore','pipe'],maxBuffer:64*1024*1024,encoding:'utf8'});
  const build=probe?probe.build(options.sourceRoot,execute):execute();
  if(build.error)throw build.error;
  if(!fs.existsSync(path))throw Error(build.stderr.slice(-500)||'Xcode produced no result bundle.');
  const get=(...args)=>execFileSync('xcrun',['xcresulttool',...args,'--path',path],{encoding:'utf8'});
  const report=JSON.parse(get('get','test-results','tests','--compact'));
  const all=nodes=>nodes.flatMap(node=>[node,...all(node.children??[])]);
  const cases=all(report.testNodes).filter(node=>node.nodeType==='Test Case');
  const hit=cases[0];
  if(cases.length!==1||hit.nodeIdentifier!==suite+'/'+method+'()'||
    !decodeURIComponent(hit.nodeIdentifierURL).endsWith('/'+target+'/'+suite+'/'+method))
    throw Error('Expected exactly one matching XCUITest without retries.');
  if(probe&&['Passed','Failed'].includes(hit.result))probe.collect(build.stdout);
  const passed=build.status===0&&hit.result==='Passed';
  const failure=hit.children?.find(node=>node.nodeType==='Failure Message');
  const sourceLocation=failure?.sourceLocation;
  const where=sourceLocation?.filePath?' at '+basename(sourceLocation.filePath)+':'+sourceLocation.lineNumber:'';
  const detail=failure?.name?failure.name+where:'XCUITest '+hit.result;
  const result={status:passed?'passed':'failed',detail:passed?'passed':detail};
  // Recording availability depends on the test plan and attachment retention.
  const output=join(artifacts,'attachments');
  try{
    get('export','attachments','--test-id',hit.nodeIdentifierURL,'--output-path',output);
    const videos=fs.readdirSync(output).filter(file=>/\.(mp4|mov|webm)$/i.test(file));
    if(videos.length===1)result.recording=join(output,videos[0]);
  }catch{ /* The result bundle remains available even without a video. */ }
  return result;
}
