import {stripVTControlCharacters} from 'node:util';

// Keep arbitrary matcher messages, DOM snapshots and string values out of the
// report. Only known numeric formats can supply diagnostics.
const scalar=/^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$/;
function numeric(s){return scalar.test(s)&&Number.isFinite(Number(s));}

export function playwrightValues(message){
  if(typeof message!=='string')return;
  const clean=stripVTControlCharacters(message).replaceAll('\r','');
  const pairs=[...clean.matchAll(/^Expected:\s*(<=|>=|<|>)?\s*(\S+)[ \t]*\nReceived:[ \t]*(\S+)[ \t]*$/gm)];
  if(pairs.length!==1)return;
  const [,sign,expected,actual]=pairs[0];
  if(!numeric(expected)||!numeric(actual))return;
  const operator=({'<':'lt','>':'gt','<=':'lte','>=':'gte'})[sign];
  return {expected:Number(expected),actual:Number(actual),...(operator?{operator}:{})};
}

export function junitValues(line){
  const m=/^INSTRUMENTATION_STATUS: stack=java\.lang\.AssertionError: expected:<([^>]+)> but was:<([^>]+)>$/.exec(line);
  if(m&&numeric(m[1])&&numeric(m[2]))return {expected:Number(m[1]),actual:Number(m[2])};
}

export function xctValues(line){
  // XCTest's common convention is XCTAssertEqual(actual, expected, accuracy: ...).
  const m=/XCTAssertEqual(?:WithAccuracy)? failed: \("([^"]+)"\) is not equal to \("([^"]+)"\)(?: \+\/- \("([^"]+)"\))?(?: -.*)?$/.exec(line);
  if(!m||!numeric(m[1])||!numeric(m[2]))return;
  const pair={expected:Number(m[2]),actual:Number(m[1])};
  if(m[3]===undefined)return {...pair,operator:'eq'};
  if(numeric(m[3])&&Number(m[3])>=0)return {...pair,operator:'within',tolerance:Number(m[3])};
}

export function captureFailureValues(){
  const setting=process.env.POISE_FAILURE_VALUES;
  return setting===undefined||setting==='1';
}

export function failureValues(events){
  if(!captureFailureValues())return {};
  const failed=events.filter(e=>e.status==='failed');
  if(failed.length!==1||!failed[0].comparison)return {};
  const {expected,actual,operator,tolerance,line}=failed[0].comparison;
  if(!Number.isFinite(expected)||!Number.isFinite(actual))return {};
  if(operator!==undefined&&!['lt','gt','lte','gte','eq','within'].includes(operator))return {};
  if(operator==='within'&&(!Number.isFinite(tolerance)||tolerance<0))return {};
  const comparison={expected,actual};
  if(operator)comparison.operator=operator;
  if(operator==='within')comparison.tolerance=tolerance;
  if(Number.isSafeInteger(line)&&line>0)comparison.line=line;
  return {comparison};
}
