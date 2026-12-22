import {createRequire} from "node:module";
const require=createRequire(import.meta.url);
export const ts=require("typescript");
export const Ajv=require("ajv");
export const resolveDependency=name=>require.resolve(name);
