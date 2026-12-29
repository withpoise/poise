// Example for a preinstalled debug app and AndroidJUnitRunner test APK.
// Pass the fully qualified class#method as test.name. Choose one device.
import {spawnSync} from 'node:child_process';

export default function run({test,options,probe}) {
  const {serial,instrumentation}=options;
  if(test.suite?.length || !/^[\w.]+#\w+$/.test(test.name) ||
     !/^[\w.]+\/[\w.]+$/.test(instrumentation??'') || !serial)
    throw Error('Expected serial, testPackage/runner and class#method');
  if(probe)probe.build(options.sourceRoot,cwd=>{
    const task=options.testTask??'assembleDebugAndroidTest';
    const apk=options.testApk;
    if(!/^[\w:]+$/.test(task)||!apk||apk.startsWith('/')||apk.includes('..')||!apk.endsWith('.apk'))
      throw Error('Set testTask and the relative testApk path in adapter options');
    const gradle=spawnSync('./gradlew',[task],{cwd,stdio:'ignore'});
    if(gradle.status!==0)throw Error('Test APK build failed');
    const install=spawnSync('adb',['-s',serial,'install','-r','-t','./'+apk],{cwd,encoding:'utf8'});
    if(install.status!==0||!/^Success\s*$/m.test(install.stdout))throw Error('Test APK installation failed');
  });
  const p=spawnSync('adb',['-s',serial,'shell','am','instrument','-w','-r',
    '-e','class',test.name,instrumentation],{encoding:'utf8'});
  if(p.error)throw p.error;
  const output=(probe?probe.collect(p.stdout):p.stdout).replaceAll('\r','');
  if(p.status!==0 || !/^INSTRUMENTATION_CODE: -1$/m.test(output) ||
     /^INSTRUMENTATION_((FAILED|ABORTED):|RESULT: (shortMsg|longMsg)=)/m.test(output))
    throw Error('Instrumentation did not finish normally. Check the device and test APK.');
  const events=[];
  let fields={};
  for(const line of output.split('\n')){
    const field=line.match(/^INSTRUMENTATION_STATUS: (class|test)=(.*)$/);
    if(field)fields[field[1]]=field[2];
    const end=line.match(/^INSTRUMENTATION_STATUS_CODE: (-?\d+)$/);
    if(end){
      events.push({id:fields.class+'#'+fields.test,code:Number(end[1])});
      fields={};
    }
  }
  if(events.length!==2 || events[0].code!==1 || events.some(e=>e.id!==test.name))
    throw Error('Expected one start and one finish for the selected Android method.');
  return events[1].code===0?{status:'passed'}:{status:'failed',detail:'Android status '+events[1].code};
}
