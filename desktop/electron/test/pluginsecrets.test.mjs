import { test } from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";
const require=createRequire(import.meta.url);
const {StudioHost}=require("../src/hostclient.js");
test("secret channel projects only presence and conceals downstream errors",async()=>{
 const host=new StudioHost("http://localhost", "token");
 let args;
 host.request=async(...a)=>{args=a; return {status:200,body:JSON.stringify({keys:["PASSWORD"],PASSWORD:"secret",restartRequired:true})}};
 assert.deepEqual(await host.pluginSecrets("tapd","save",{PASSWORD:"secret"},"/rt/r2"),{keys:["PASSWORD"],restartRequired:true});
 assert.equal(args[1],"/rt/r2/plugins/tapd/secrets");
 host.request=async()=>{throw new Error("secret")};
 await assert.rejects(host.pluginSecrets("tapd","status"),e=>!e.message.includes("secret"));
});
